// Package mentions trata as mensagens que marcam o bot (@Foxy): comandos de
// música ou conversa com a IA.
package mentions

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	dbot "github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

const (
	// mentionTimeout é quanto tempo esperamos o modelo antes de desistir.
	mentionTimeout = 2 * time.Minute
	// fallbackReply é enviado quando a IA falha (Ollama fora do ar, timeout...).
	fallbackReply = "Tô sem cérebro agora 😅 Tenta de novo daqui a pouco."
	// noContentReply é enviado quando o Discord não entrega o texto da mensagem
	// (acontece se a intent Message Content for desativada no Developer Portal:
	// aí o texto de quem marca o cargo do bot chega vazio).
	noContentReply = "Não consegui ler sua mensagem 😕 Tenta me marcar de novo."
)

// Handler responde às menções ao bot.
type Handler struct {
	ai    *agent.Assistant
	music *music.Commands
	// historySize é quantas mensagens anteriores do canal vão como contexto.
	historySize int
	log         *slog.Logger
}

// New cria o handler. music pode ser nil (sem comandos de música).
func New(ai *agent.Assistant, musicCmds *music.Commands, historySize int, log *slog.Logger) *Handler {
	return &Handler{ai: ai, music: musicCmds, historySize: historySize, log: log}
}

// OnGuildMessageCreate trata cada mensagem nova num servidor: se marcar o
// bot, executa um comando de música ou responde com a IA.
func (b *Handler) OnGuildMessageCreate(e *events.GuildMessageCreate) {
	m := e.Message
	// Ignora bots (inclusive o próprio, evitando loops) e webhooks.
	if m.Author.Bot || m.WebhookID != nil {
		return
	}
	botID := selfID(e.Client())
	botRoles := botRoleMentions(m, botID, func(roleID snowflake.ID) (discord.Role, bool) {
		return e.Client().Caches.Role(e.GuildID, roleID)
	})
	if !mentionsUser(m, botID) && len(botRoles) == 0 {
		b.log.Debug("mensagem ignorada: não marca o bot",
			"canal", m.ChannelID, "usuario", m.Author.Username,
			"mencoes", len(m.Mentions), "cargos_mencionados", m.MentionRoles,
			"tamanho_texto", len(m.Content))
		return
	}

	log := b.log.With("canal", m.ChannelID, "usuario", m.Author.Username)
	log.Debug("menção recebida", "via_cargo", len(botRoles) > 0, "tamanho_texto", len(m.Content))
	defer func() {
		if r := recover(); r != nil {
			log.Error("panic ao responder menção", "panic", r)
		}
	}()

	client := e.Client().Rest

	// Com a intent Message Content o texto sempre chega; sem ela, o Discord só
	// entrega o texto de mensagens que marcam o usuário do bot (não o cargo).
	// Se chegou vazio, não há pergunta para a IA.
	if strings.TrimSpace(m.Content) == "" {
		log.Warn("menção chegou sem texto: a intent Message Content está ativada no Developer Portal?", "via_cargo", len(botRoles) > 0)
		if err := sendReply(client, m, noContentReply, log); err != nil {
			log.Error("erro ao enviar resposta", "erro", err)
		}
		return
	}

	// Atalho: comandos no formato exato (@Foxy toca <link>, pula, para, fila)
	// são executados direto, sem esperar a IA (e funcionam com o Ollama fora).
	if action, arg := music.ParseAction(m.Content); b.music != nil && action != music.ActionNone {
		stopTyping := keepTyping(client, m.ChannelID) // baixar a música leva alguns segundos
		reply := b.music.Handle(e, authorName(m), action, arg)
		stopTyping()
		if err := sendReply(client, m, reply, log); err != nil {
			log.Error("erro ao enviar resposta", "erro", err)
		}
		return
	}

	stopTyping := keepTyping(client, m.ChannelID)
	defer stopTyping()

	ctx, cancel := context.WithTimeout(context.Background(), mentionTimeout)
	defer cancel()

	start := time.Now()
	history := b.channelHistory(client, m, botID, log)
	question := toTurn(m, botID)
	question.Content = replaceRoleMentions(question.Content, botRoles)

	// A IA recebe o catálogo de ações e diz se a mensagem pede alguma
	// ("coloca essa pra gente ouvir <link>" → tocar_musica).
	var actions []agent.Action
	if b.music != nil {
		actions = catalog()
	}
	res, err := b.ai.Answer(ctx, history, question, actions)
	answer := res.Reply
	switch {
	case err != nil:
		log.Error("erro ao gerar resposta da IA", "erro", err)
		answer = fallbackReply
	case res.Action != nil:
		answer = b.runAction(e, res, history, log)
	}
	stopTyping()

	if err := sendReply(client, m, answer, log); err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return
	}
	log.Info("respondeu menção", "historico", len(history), "duracao", time.Since(start).Round(time.Millisecond))
}

// runAction executa a ação do catálogo que a IA escolheu e devolve a
// resposta para o canal.
func (b *Handler) runAction(e *events.GuildMessageCreate, res agent.Result, history []agent.Turn, log *slog.Logger) string {
	action, ok := musicActionFor(res.Action.Name)
	if !ok {
		return res.Reply
	}

	var arg string
	if action == music.ActionPlay {
		// Só aceita link que aparece de verdade na conversa.
		texts := []string{e.Message.Content}
		for _, t := range history {
			texts = append(texts, t.Content)
		}
		arg = trustedLink(res.Action.Args["link"], texts...)
		if arg == "" && res.Action.Args["link"] != "" {
			log.Warn("IA devolveu um link que não está nas mensagens; ignorado", "link", res.Action.Args["link"])
		}
	}

	log.Info("IA pediu ação do catálogo", "acao", res.Action.Name, "link", arg)
	return b.music.Handle(e, authorName(e.Message), action, arg)
}

// sendReply responde à mensagem m. Se a mensagem original tiver sido apagada
// enquanto a IA pensava, o Discord recusa a resposta (400); nesse caso envia
// como mensagem normal no canal.
func sendReply(client rest.Rest, m discord.Message, content string, log *slog.Logger) error {
	msg := discord.NewMessageCreate().
		WithContent(content).
		// Texto gerado por IA: só notifica quem perguntou, nunca @everyone/cargos.
		WithAllowedMentions(&discord.AllowedMentions{
			Parse:       []discord.AllowedMentionType{},
			Roles:       []snowflake.ID{},
			Users:       []snowflake.ID{},
			RepliedUser: true,
		})

	_, err := client.CreateMessage(m.ChannelID, msg.WithMessageReferenceByID(m.ID))
	var restErr *rest.Error
	if errors.As(err, &restErr) && restErr.Response != nil && restErr.Response.StatusCode == http.StatusBadRequest {
		log.Warn("não consegui responder à mensagem original, enviando no canal", "erro", err)
		_, err = client.CreateMessage(m.ChannelID, msg)
	}
	return err
}

// channelHistory busca as mensagens anteriores do canal, da mais antiga à
// mais recente, para a IA ter o contexto da conversa. Mensagens sem texto
// (só imagem, ou texto escondido pelo Discord sem a intent Message Content)
// são ignoradas.
func (b *Handler) channelHistory(client rest.Rest, m discord.Message, botID snowflake.ID, log *slog.Logger) []agent.Turn {
	if b.historySize == 0 {
		return nil
	}
	msgs, err := client.GetMessages(m.ChannelID, 0, m.ID, 0, b.historySize)
	if err != nil {
		// Ex.: sem a permissão Read Message History. Segue sem contexto.
		log.Warn("não consegui ler o histórico do canal", "erro", err)
		return nil
	}

	turns := make([]agent.Turn, 0, len(msgs))
	for i := len(msgs) - 1; i >= 0; i-- { // a API devolve do mais novo ao mais antigo
		if msgs[i].Content == "" {
			continue
		}
		turns = append(turns, toTurn(msgs[i], botID))
	}
	return turns
}

// toTurn converte uma mensagem do Discord em um turno da conversa.
func toTurn(m discord.Message, botID snowflake.ID) agent.Turn {
	return agent.Turn{
		Author:  authorName(m),
		FromBot: m.Author.ID == botID,
		Content: replaceMentions(m.Content, m.Mentions),
	}
}

// replaceMentions troca <@123...> (e o formato antigo <@!123...>) por @nome,
// para o modelo entender quem foi marcado.
func replaceMentions(content string, users []discord.User) string {
	if len(users) == 0 {
		return content
	}
	pairs := make([]string, 0, len(users)*4)
	for _, u := range users {
		id := u.ID.String()
		name := "@" + u.EffectiveName()
		pairs = append(pairs, "<@"+id+">", name, "<@!"+id+">", name)
	}
	return strings.NewReplacer(pairs...).Replace(content)
}

// authorName devolve o apelido no servidor, o nome de exibição ou o username.
func authorName(m discord.Message) string {
	if m.Member != nil && m.Member.Nick != nil && *m.Member.Nick != "" {
		return *m.Member.Nick
	}
	return m.Author.EffectiveName()
}

// botRoleMentions devolve os cargos do próprio bot (criados pelo Discord ao
// convidá-lo, com o mesmo nome) que a mensagem marca. role busca o cargo
// pelo ID (no cache do servidor).
func botRoleMentions(m discord.Message, botID snowflake.ID, role func(snowflake.ID) (discord.Role, bool)) []discord.Role {
	var found []discord.Role
	for _, id := range m.MentionRoles {
		r, ok := role(id)
		if ok && r.Tags != nil && r.Tags.BotID != nil && *r.Tags.BotID == botID {
			found = append(found, r)
		}
	}
	return found
}

// replaceRoleMentions troca <@&id> dos cargos dados por @nome-do-cargo.
func replaceRoleMentions(content string, roles []discord.Role) string {
	for _, r := range roles {
		content = strings.ReplaceAll(content, "<@&"+r.ID.String()+">", "@"+r.Name)
	}
	return content
}

// mentionsUser diz se a mensagem marca diretamente o usuário (@bot).
// Não conta @everyone, @here nem menções de cargo.
func mentionsUser(m discord.Message, userID snowflake.ID) bool {
	for _, u := range m.Mentions {
		if u.ID == userID {
			return true
		}
	}
	return false
}

// keepTyping mostra "digitando..." no canal até stop ser chamada.
// O indicador do Discord dura ~10s, então é renovado periodicamente.
func keepTyping(client rest.Rest, channelID snowflake.ID) (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(8 * time.Second)
		defer t.Stop()
		for {
			_ = client.SendTyping(channelID)
			select {
			case <-done:
				return
			case <-t.C:
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

// selfID devolve o ID do usuário do bot. Vem do cache (preenchido no Ready);
// antes disso, usa o ID tirado do token, que para bots é o mesmo.
func selfID(c *dbot.Client) snowflake.ID {
	if id := c.ID(); id != 0 {
		return id
	}
	return c.ApplicationID
}
