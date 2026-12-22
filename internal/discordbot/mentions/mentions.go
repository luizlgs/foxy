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
	"unicode"
	"unicode/utf8"

	dbot "github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/discordbot/catalog"
	"foxy/internal/discordbot/followup"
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

// Handler responde às menções ao bot e às mensagens logo depois delas.
type Handler struct {
	ai    *agent.Assistant
	music *music.Commands
	// historySize é quantas mensagens anteriores do canal vão como contexto.
	historySize int
	// followUps conta as próximas mensagens (sem menção) que o bot lê depois
	// de responder a uma menção.
	followUps *followup.Window
	log       *slog.Logger
}

// New cria o handler. music pode ser nil (sem comandos de música).
func New(ai *agent.Assistant, musicCmds *music.Commands, historySize int, log *slog.Logger) *Handler {
	return &Handler{ai: ai, music: musicCmds, historySize: historySize, followUps: followup.New(), log: log}
}

// OnGuildMessageCreate trata cada mensagem nova num servidor:
//
//   - se marcar o bot, executa um comando de música ou responde com a IA, e
//     abre uma janela para as próximas mensagens do canal;
//   - se não marcar mas estiver nessa janela, a IA decide se a mensagem é
//     para o bot (worthResponse) e, se for, responde só com texto;
//   - senão, ignora.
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
	if mentionsUser(m, botID) || len(botRoles) > 0 {
		b.handleMention(e, botID, botRoles)
		return
	}
	if b.followUps.Take(m.ChannelID) {
		b.handleFollowUp(e, botID)
		return
	}
	b.log.Debug("mensagem ignorada: não marca o bot",
		"canal", m.ChannelID, "usuario", m.Author.Username,
		"mencoes", len(m.Mentions), "cargos_mencionados", m.MentionRoles,
		"tamanho_texto", len(m.Content))
}

// handleMention responde a uma mensagem que marcou o bot. Depois de
// responder, abre a janela de mensagens seguintes do canal.
func (b *Handler) handleMention(e *events.GuildMessageCreate, botID snowflake.ID, botRoles []discord.Role) {
	m := e.Message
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
		b.replyToMention(client, m, noContentReply, log)
		return
	}

	// Atalho: comandos no formato exato (@Foxy toca <link>, pula, para, fila)
	// são executados direto, sem esperar a IA (e funcionam com o Ollama fora).
	if action, arg := music.ParseAction(m.Content); b.music != nil && action != music.ActionNone {
		stopTyping := keepTyping(client, m.ChannelID) // baixar a música leva alguns segundos
		reply := b.music.Handle(e, authorName(m), action, arg)
		stopTyping()
		b.replyToMention(client, m, reply, log)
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
		actions = catalog.Actions()
	}
	res, err := b.ai.Answer(ctx, agent.Request{
		History:   history,
		Question:  question,
		Mentioned: true,
		Catalog:   actions,
	})
	answer := res.Reply
	switch {
	case err != nil:
		log.Error("erro ao gerar resposta da IA", "erro", err)
		answer = fallbackReply
	case res.Action != nil:
		answer = b.runAction(e, res, history, log)
	}
	stopTyping()

	if b.replyToMention(client, m, answer, log) {
		log.Info("respondeu menção", "historico", len(history), "duracao", time.Since(start).Round(time.Millisecond))
	}
}

// replyToMention responde à menção e, se deu certo, abre a janela de
// mensagens seguintes do canal (+4, até 10). Uma mensagem com várias menções
// ao bot passa por aqui uma vez só, então soma uma vez.
func (b *Handler) replyToMention(client rest.Rest, m discord.Message, content string, log *slog.Logger) bool {
	if err := sendReply(client, m, content, log); err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return false
	}
	b.followUps.Grant(m.ChannelID)
	log.Debug("janela de mensagens seguintes aberta", "restantes", b.followUps.Left(m.ChannelID))
	return true
}

// handleFollowUp trata uma mensagem sem menção dentro da janela aberta por
// uma menção. A IA decide se ela é para o bot (worthResponse); se for, ele
// responde só com texto (nada de ações, como tocar música). Sem mensagem de
// erro: na dúvida, o bot fica quieto. "Digitando…" só aparece se o nome do
// bot estiver no texto, porque aí é provável que a mensagem seja para ele.
func (b *Handler) handleFollowUp(e *events.GuildMessageCreate, botID snowflake.ID) {
	m := e.Message
	log := b.log.With("canal", m.ChannelID, "usuario", m.Author.Username, "restantes", b.followUps.Left(m.ChannelID))
	defer func() {
		if r := recover(); r != nil {
			log.Error("panic ao avaliar mensagem seguinte", "panic", r)
		}
	}()
	if strings.TrimSpace(m.Content) == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), mentionTimeout)
	defer cancel()

	start := time.Now()
	client := e.Client().Rest
	stopTyping := func() {}
	if containsName(m.Content, botNames(e.Client())...) {
		stopTyping = keepTyping(client, m.ChannelID)
	}
	defer stopTyping()

	history := b.channelHistory(client, m, botID, log)
	res, err := b.ai.Answer(ctx, agent.Request{
		History:   history,
		Question:  toTurn(m, botID),
		Mentioned: false, // sem catálogo: aqui o bot só responde com texto
	})
	stopTyping()
	if err != nil {
		log.Warn("erro ao avaliar mensagem seguinte", "erro", err)
		return
	}
	if !res.WorthResponse {
		log.Debug("mensagem seguinte não é para o bot", "duracao", time.Since(start).Round(time.Millisecond))
		return
	}

	if err := sendReply(client, m, res.Reply, log); err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return
	}
	log.Info("respondeu mensagem seguinte (sem menção)", "duracao", time.Since(start).Round(time.Millisecond))
}

// botNames devolve os nomes do bot (usuário e nome de exibição), tirados do
// próprio usuário dele no Discord.
func botNames(c *dbot.Client) []string {
	self, ok := c.Caches.SelfUser()
	if !ok {
		return nil
	}
	names := []string{self.Username}
	if self.GlobalName != nil && *self.GlobalName != "" {
		names = append(names, *self.GlobalName)
	}
	return names
}

// containsName diz se o texto cita algum dos nomes como palavra inteira,
// sem diferenciar maiúsculas: "valeu Foxy!" sim, "foxyzinho" não.
func containsName(text string, names ...string) bool {
	lower := strings.ToLower(text)
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		for start := 0; ; {
			i := strings.Index(lower[start:], name)
			if i < 0 {
				break
			}
			i += start
			end := i + len(name)
			before, _ := utf8.DecodeLastRuneInString(lower[:i])
			after, _ := utf8.DecodeRuneInString(lower[end:])
			if (i == 0 || !isWordRune(before)) && (end == len(lower) || !isWordRune(after)) {
				return true
			}
			start = i + 1
		}
	}
	return false
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// runAction executa a ação do catálogo que a IA escolheu e devolve a
// resposta para o canal.
func (b *Handler) runAction(e *events.GuildMessageCreate, res agent.Result, history []agent.Turn, log *slog.Logger) string {
	action, ok := catalog.MusicAction(res.Action.Name)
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
		arg = catalog.TrustedLink(res.Action.Args["link"], texts...)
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
