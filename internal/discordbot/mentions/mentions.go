package mentions

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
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
	"foxy/internal/discordbot/history"
	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

const (
	mentionTimeout = 2 * time.Minute
	maxPerFetch    = 100
	fallbackReply  = "Tô sem cérebro agora 😅 Tenta de novo daqui a pouco."
	noContentReply = "Não consegui ler sua mensagem 😕 Tenta me marcar de novo."
)

type Handler struct {
	ai        *agent.Assistant
	music     *music.Commands
	history   *history.Window
	followUps *followup.Window
	log       *slog.Logger
}

func New(ai *agent.Assistant, musicCmds *music.Commands, historySize int, log *slog.Logger) *Handler {
	return &Handler{ai: ai, music: musicCmds, history: history.New(historySize), followUps: followup.New(), log: log}
}

func (b *Handler) OnGuildMessageCreate(e *events.GuildMessageCreate) {
	m := e.Message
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
	named := containsName(m.Content, botNames(e.Client())...)
	if b.reads(m.ChannelID, named) {
		b.handleFollowUp(e, botID, named)
		return
	}
	b.log.Debug("mensagem ignorada: não marca nem cita o bot",
		"canal", m.ChannelID, "usuario", m.Author.Username,
		"mencoes", len(m.Mentions), "cargos_mencionados", m.MentionRoles,
		"tamanho_texto", len(m.Content))
}

func (b *Handler) reads(channelID snowflake.ID, named bool) bool {
	return b.followUps.Take(channelID) || named
}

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

	if strings.TrimSpace(m.Content) == "" {
		log.Warn("menção chegou sem texto: a intent Message Content está ativada no Developer Portal?", "via_cargo", len(botRoles) > 0)
		b.replyToMention(client, m, noContentReply, log)
		return
	}

	if action, links := music.ParseAction(m.Content); b.music != nil && action != music.ActionNone {
		stopTyping := keepTyping(client, m.ChannelID)
		if action == music.ActionPlay && len(links) == 0 {
			if last := catalog.LastLink(userTexts(b.channelHistory(client, m, botID, log))...); last != "" {
				links = []string{last}
			}
			log.Debug("pedido sem link: procurando no histórico", "links", links)
		}
		reply := b.music.Handle(e, authorName(m), action, links)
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

	res, err := b.ai.Answer(ctx, agent.Request{
		History:   history,
		Question:  question,
		Mentioned: true,
		Catalog:   b.actions(),
		Links:     catalog.RecentLinks(history),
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

func (b *Handler) replyToMention(client rest.Rest, m discord.Message, content string, log *slog.Logger) bool {
	if err := sendReply(client, m, content, log); err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return false
	}
	b.followUps.Grant(m.ChannelID)
	log.Debug("janela de mensagens seguintes aberta", "restantes", b.followUps.Left(m.ChannelID))
	return true
}

func (b *Handler) handleFollowUp(e *events.GuildMessageCreate, botID snowflake.ID, named bool) {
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
	if named {
		stopTyping = keepTyping(client, m.ChannelID)
	}
	defer stopTyping()

	history := b.channelHistory(client, m, botID, log)
	res, err := b.ai.Answer(ctx, agent.Request{
		History:   history,
		Question:  toTurn(m, botID),
		Mentioned: false,
		Named:     named,
		Catalog:   b.actions(),
		Links:     catalog.RecentLinks(history),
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

	answer := res.Reply
	if res.Action != nil {
		stopAction := keepTyping(client, m.ChannelID)
		defer stopAction()
		answer = b.runAction(e, res, history, log)
		stopAction()
	}

	if err := sendReply(client, m, answer, log); err != nil {
		log.Error("erro ao enviar resposta", "erro", err)
		return
	}
	log.Info("respondeu mensagem sem menção", "citou_nome", named, "duracao", time.Since(start).Round(time.Millisecond))
}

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

func (b *Handler) actions() []agent.Action {
	if b.music == nil {
		return nil
	}
	return catalog.Actions()
}

func (b *Handler) runAction(e *events.GuildMessageCreate, res agent.Result, history []agent.Turn, log *slog.Logger) string {
	action, ok := catalog.MusicAction(res.Action.Name)
	if !ok {
		return res.Reply
	}

	var links []string
	if action == music.ActionPlay {
		texts := append(userTexts(history), e.Message.Content)
		asked := res.Action.Args["links"]
		links = catalog.TrustedLinks(asked, texts...)
		if len(links) < len(asked) {
			log.Warn("IA devolveu links que não estão nas mensagens; ignorados", "links", asked, "aceitos", links)
		}
	}

	log.Info("IA pediu ação do catálogo", "acao", res.Action.Name, "links", links)
	return b.music.Handle(e, authorName(e.Message), action, links)
}

func userTexts(history []agent.Turn) []string {
	texts := make([]string, 0, len(history)+1)
	for _, t := range history {
		if !t.FromBot {
			texts = append(texts, t.Content)
		}
	}
	return texts
}

func sendReply(client rest.Rest, m discord.Message, content string, log *slog.Logger) error {
	msg := discord.NewMessageCreate().
		WithContent(content).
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

func (b *Handler) channelHistory(client rest.Rest, m discord.Message, botID snowflake.ID, log *slog.Logger) []agent.Turn {
	if b.history.Size() == 0 {
		return nil
	}
	limit := b.history.Limit()
	page := min(limit, maxPerFetch)
	msgs, err := client.GetMessages(m.ChannelID, 0, m.ID, 0, page)
	if err != nil {
		log.Warn("não consegui ler o histórico do canal", "erro", err)
		return nil
	}
	if len(msgs) == page && limit > page && !b.history.Covers(m.ChannelID, msgs[page-1].ID) {
		older, err := client.GetMessages(m.ChannelID, 0, msgs[page-1].ID, 0, limit-page)
		if err != nil {
			log.Warn("não consegui ler o começo do histórico do canal", "erro", err)
		}
		msgs = append(msgs, older...)
	}
	slices.Reverse(msgs)

	ids := make([]snowflake.ID, len(msgs))
	for i, msg := range msgs {
		ids[i] = msg.ID
	}
	msgs = msgs[b.history.Cut(m.ChannelID, ids):]

	turns := make([]agent.Turn, 0, len(msgs))
	for _, msg := range msgs {
		if msg.Content != "" {
			turns = append(turns, toTurn(msg, botID))
		}
	}
	return turns
}

func toTurn(m discord.Message, botID snowflake.ID) agent.Turn {
	return agent.Turn{
		Author:  authorName(m),
		FromBot: m.Author.ID == botID,
		Content: replaceMentions(m.Content, m.Mentions),
	}
}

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

func authorName(m discord.Message) string {
	if m.Member != nil && m.Member.Nick != nil && *m.Member.Nick != "" {
		return *m.Member.Nick
	}
	return m.Author.EffectiveName()
}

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

func replaceRoleMentions(content string, roles []discord.Role) string {
	for _, r := range roles {
		content = strings.ReplaceAll(content, "<@&"+r.ID.String()+">", "@"+r.Name)
	}
	return content
}

func mentionsUser(m discord.Message, userID snowflake.ID) bool {
	for _, u := range m.Mentions {
		if u.ID == userID {
			return true
		}
	}
	return false
}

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

func selfID(c *dbot.Client) snowflake.ID {
	if id := c.ID(); id != 0 {
		return id
	}
	return c.ApplicationID
}
