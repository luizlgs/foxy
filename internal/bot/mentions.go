package bot

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"foxy/internal/assistant"
)

const (
	// mentionTimeout é quanto tempo esperamos o modelo antes de desistir.
	mentionTimeout = 2 * time.Minute
	// fallbackReply é enviado quando a IA falha (Ollama fora do ar, timeout...).
	fallbackReply = "Tô sem cérebro agora 😅 Tenta de novo daqui a pouco."
)

// onMessageCreate responde com a IA às mensagens que marcam o bot (@Foxy).
func (b *Bot) onMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Ignora outros bots e o próprio bot (evita loops).
	if m.Author == nil || m.Author.Bot {
		return
	}
	botID := s.State.User.ID
	if !mentionsUser(m.Message, botID) {
		return
	}

	log := b.log.With("canal", m.ChannelID, "usuario", m.Author.String())
	defer func() {
		if r := recover(); r != nil {
			log.Error("panic ao responder menção", "panic", r)
		}
	}()

	stopTyping := keepTyping(s, m.ChannelID)
	defer stopTyping()

	ctx, cancel := context.WithTimeout(context.Background(), mentionTimeout)
	defer cancel()

	start := time.Now()
	history := b.channelHistory(s, m.Message, botID, log)
	answer, err := b.ai.Answer(ctx, history, toTurn(m.Message, botID))
	if err != nil {
		log.Error("erro ao gerar resposta da IA", "erro", err)
		answer = fallbackReply
	}
	stopTyping()

	ref := m.Reference()
	failIfGone := false
	ref.FailIfNotExists = &failIfGone // se apagarem a pergunta, envia mesmo assim

	_, err = s.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
		Content:   answer,
		Reference: ref,
		// Texto gerado por IA: só notifica quem perguntou, nunca @everyone/cargos.
		AllowedMentions: &discordgo.MessageAllowedMentions{RepliedUser: true},
	})
	if err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return
	}
	log.Info("respondeu menção", "historico", len(history), "duracao", time.Since(start).Round(time.Millisecond))
}

// channelHistory busca as mensagens anteriores do canal, da mais antiga à
// mais recente. Sem a intent Message Content o Discord devolve texto vazio
// nas mensagens que não envolvem o bot; essas são ignoradas, então o
// contexto fica sendo só a conversa com o bot.
func (b *Bot) channelHistory(s *discordgo.Session, m *discordgo.Message, botID string, log *slog.Logger) []assistant.Turn {
	if b.historySize == 0 {
		return nil
	}
	msgs, err := s.ChannelMessages(m.ChannelID, b.historySize, m.ID, "", "")
	if err != nil {
		// Ex.: sem a permissão Read Message History. Segue sem contexto.
		log.Warn("não consegui ler o histórico do canal", "erro", err)
		return nil
	}

	turns := make([]assistant.Turn, 0, len(msgs))
	for idx := len(msgs) - 1; idx >= 0; idx-- { // a API devolve do mais novo ao mais antigo
		msg := msgs[idx]
		if msg.Author == nil || msg.Content == "" {
			continue
		}
		turns = append(turns, toTurn(msg, botID))
	}
	return turns
}

// toTurn converte uma mensagem do Discord em um turno da conversa.
func toTurn(m *discordgo.Message, botID string) assistant.Turn {
	return assistant.Turn{
		Author:  authorName(m),
		FromBot: m.Author != nil && m.Author.ID == botID,
		// Troca <@123...> por @nome para o modelo entender.
		Content: m.ContentWithMentionsReplaced(),
	}
}

// authorName devolve o apelido no servidor, o nome de exibição ou o username.
func authorName(m *discordgo.Message) string {
	if m.Member != nil && m.Member.Nick != "" {
		return m.Member.Nick
	}
	if m.Author == nil {
		return ""
	}
	if m.Author.GlobalName != "" {
		return m.Author.GlobalName
	}
	return m.Author.Username
}

// mentionsUser diz se a mensagem marca diretamente o usuário (@bot).
// Não conta @everyone, @here nem menções de cargo.
func mentionsUser(m *discordgo.Message, userID string) bool {
	for _, u := range m.Mentions {
		if u.ID == userID {
			return true
		}
	}
	return false
}

// keepTyping mostra "digitando..." no canal até stop ser chamada.
// O indicador do Discord dura ~10s, então é renovado periodicamente.
func keepTyping(s *discordgo.Session, channelID string) (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(8 * time.Second)
		defer t.Stop()
		for {
			_ = s.ChannelTyping(channelID)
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
