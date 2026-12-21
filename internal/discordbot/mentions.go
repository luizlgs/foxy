package discordbot

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/ollamaagent"
)

const (
	// mentionTimeout é quanto tempo esperamos o modelo antes de desistir.
	mentionTimeout = 2 * time.Minute
	// fallbackReply é enviado quando a IA falha (Ollama fora do ar, timeout...).
	fallbackReply = "Tô sem cérebro agora 😅 Tenta de novo daqui a pouco."
)

// onGuildMessageCreate responde com a IA às mensagens que marcam o bot (@Foxy).
func (b *Bot) onGuildMessageCreate(e *events.GuildMessageCreate) {
	m := e.Message
	// Ignora bots (inclusive o próprio, evitando loops) e webhooks.
	if m.Author.Bot || m.WebhookID != nil {
		return
	}
	botID := selfID(e.Client())
	if !mentionsUser(m, botID) {
		return
	}

	log := b.log.With("canal", m.ChannelID, "usuario", m.Author.Username)
	defer func() {
		if r := recover(); r != nil {
			log.Error("panic ao responder menção", "panic", r)
		}
	}()

	client := e.Client().Rest
	stopTyping := keepTyping(client, m.ChannelID)
	defer stopTyping()

	ctx, cancel := context.WithTimeout(context.Background(), mentionTimeout)
	defer cancel()

	start := time.Now()
	history := b.channelHistory(client, m, botID, log)
	answer, err := b.ai.Answer(ctx, history, toTurn(m, botID))
	if err != nil {
		log.Error("erro ao gerar resposta da IA", "erro", err)
		answer = fallbackReply
	}
	stopTyping()

	if err := sendReply(client, m, answer, log); err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return
	}
	log.Info("respondeu menção", "historico", len(history), "duracao", time.Since(start).Round(time.Millisecond))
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
// mais recente. Sem a intent Message Content o Discord devolve texto vazio
// nas mensagens que não envolvem o bot; essas são ignoradas, então o
// contexto fica sendo só a conversa com o bot.
func (b *Bot) channelHistory(client rest.Rest, m discord.Message, botID snowflake.ID, log *slog.Logger) []ollamaagent.Turn {
	if b.historySize == 0 {
		return nil
	}
	msgs, err := client.GetMessages(m.ChannelID, 0, m.ID, 0, b.historySize)
	if err != nil {
		// Ex.: sem a permissão Read Message History. Segue sem contexto.
		log.Warn("não consegui ler o histórico do canal", "erro", err)
		return nil
	}

	turns := make([]ollamaagent.Turn, 0, len(msgs))
	for i := len(msgs) - 1; i >= 0; i-- { // a API devolve do mais novo ao mais antigo
		if msgs[i].Content == "" {
			continue
		}
		turns = append(turns, toTurn(msgs[i], botID))
	}
	return turns
}

// toTurn converte uma mensagem do Discord em um turno da conversa.
func toTurn(m discord.Message, botID snowflake.ID) ollamaagent.Turn {
	return ollamaagent.Turn{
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
