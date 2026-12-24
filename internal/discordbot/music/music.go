package music

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
)

const (
	downloadTimeout = 3 * time.Minute
	maxPerRequest   = 10
)

type Action int

const (
	ActionNone Action = iota
	ActionPlay
	ActionSkip
	ActionStop
	ActionQueue
)

var mentionToken = regexp.MustCompile(`<@[!&]?\d+>`)

var (
	playWords  = map[string]bool{"toca": true, "tocar": true, "toque": true, "play": true}
	skipWords  = map[string]bool{"pula": true, "pular": true, "skip": true, "proxima": true, "próxima": true}
	stopWords  = map[string]bool{"para": true, "parar": true, "stop": true, "sai": true, "sair": true}
	queueWords = map[string]bool{"fila": true, "queue": true}
)

func ParseAction(content string) (Action, []string) {
	fields := strings.Fields(mentionToken.ReplaceAllString(content, " "))
	if len(fields) == 0 {
		return ActionNone, nil
	}
	word := strings.ToLower(strings.TrimRight(fields[0], ",.!?:"))

	switch {
	case playWords[word]:
		if urls := FindURLs(strings.Join(fields[1:], " ")); len(urls) > 0 {
			return ActionPlay, urls
		}
		if len(fields) == 1 {
			return ActionPlay, nil
		}
		return ActionNone, nil
	case len(fields) > 1:
		return ActionNone, nil
	case skipWords[word]:
		return ActionSkip, nil
	case stopWords[word]:
		return ActionStop, nil
	case queueWords[word]:
		return ActionQueue, nil
	}
	return ActionNone, nil
}

type Commands struct {
	Manager    *Manager
	Downloader Downloader
	Log        *slog.Logger
}

func (c *Commands) Handle(e *events.GuildMessageCreate, requester string, action Action, links []string) string {
	switch action {
	case ActionPlay:
		return c.play(e, requester, links)

	case ActionSkip:
		t, err := c.Manager.Skip(e.GuildID)
		if errors.Is(err, ErrNotPlaying) {
			return "Não tem nada tocando 🤷"
		}
		return fmt.Sprintf("⏭️ Pulei **%s**", t.Title)

	case ActionStop:
		if err := c.Manager.Stop(e.GuildID); errors.Is(err, ErrNotPlaying) {
			return "Não tem nada tocando 🤷"
		}
		return "⏹️ Parei a música e saí do canal de voz."

	case ActionQueue:
		return formatQueue(c.Manager.Queue(e.GuildID))
	}
	return ""
}

func (c *Commands) play(e *events.GuildMessageCreate, requester string, asked []string) string {
	if len(asked) == 0 {
		return "Manda o link junto: `@Foxy toca https://music.youtube.com/watch?v=...`"
	}
	var links []string
	for _, raw := range asked {
		link, err := NormalizeURL(raw)
		if err != nil {
			c.Log.Info("link recusado", "link", raw)
			continue
		}
		links = append(links, link)
	}
	if len(links) == 0 {
		return "Esse link não rola 😕 Só aceito links do YouTube ou YouTube Music."
	}

	vs, ok := e.Client().Caches.VoiceState(e.GuildID, e.Message.Author.ID)
	if !ok || vs.ChannelID == nil {
		return "Entra num canal de voz primeiro 🎧"
	}

	log := c.Log.With("canal", e.ChannelID, "usuario", e.Message.Author.Username)
	reply := c.addAll(e.GuildID, *vs.ChannelID, requester, links, log)
	if refused := len(asked) - len(links); refused > 0 {
		reply += fmt.Sprintf("\n😕 Ignorei %d link(s): só aceito YouTube ou YouTube Music.", refused)
	}
	return reply
}

func (c *Commands) addAll(guildID, channelID snowflake.ID, requester string, links []string, log *slog.Logger) string {
	extra := 0
	if len(links) > maxPerRequest {
		extra = len(links) - maxPerRequest
		links = links[:maxPerRequest]
	}

	var lines []string
	added, tried := 0, 0
	stopped := func() bool { return added > 0 && !c.Manager.Active(guildID) }
	for _, link := range links {
		if stopped() {
			break
		}
		track, err := c.download(link, log)
		if err != nil {
			tried++
			if len(links) == 1 {
				return "Não consegui baixar essa música 😕 Ela pode ser privada, longa demais ou estar indisponível."
			}
			lines = append(lines, fmt.Sprintf("😕 Não consegui baixar: <%s>", link))
			continue
		}
		if stopped() {
			track.Cleanup()
			break
		}
		track.RequestedBy = requester

		pos, err := c.Manager.Enqueue(guildID, channelID, track)
		if err != nil {
			track.Cleanup()
			log.Error("erro ao entrar no canal de voz", "canal_voz", channelID, "erro", err)
			lines = append(lines, "Não consegui entrar no canal de voz 😕 Confere se eu tenho as permissões **Conectar** e **Falar**.")
			return strings.Join(lines, "\n")
		}
		added++
		tried++
		if pos == 0 {
			lines = append(lines, fmt.Sprintf("🎶 Tocando agora: **%s**", track.Title))
		} else {
			lines = append(lines, fmt.Sprintf("➕ Na fila (#%d): **%s**", pos, track.Title))
		}
	}
	if tried < len(links) {
		lines = append(lines, "⏹️ A música foi parada, então não adicionei o resto.")
	}
	if extra > 0 {
		lines = append(lines, fmt.Sprintf("✋ Só adiciono %d por pedido, ficaram %d de fora.", maxPerRequest, extra))
	}
	return strings.Join(lines, "\n")
}

func (c *Commands) download(link string, log *slog.Logger) (Track, error) {
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	start := time.Now()
	track, err := c.Downloader.Download(ctx, link)
	if err != nil {
		log.Error("erro ao baixar música", "link", link, "erro", err)
		return Track{}, err
	}
	log.Info("música baixada", "musica", track.Title, "duracao", time.Since(start).Round(time.Millisecond))
	return track, nil
}

func formatQueue(current *Track, queue []Track) string {
	if current == nil && len(queue) == 0 {
		return "A fila está vazia 🤷 Pede uma com `@Foxy toca <link>`."
	}
	var sb strings.Builder
	if current != nil {
		fmt.Fprintf(&sb, "🎶 Tocando: **%s** (pedido por %s)\n", current.Title, current.RequestedBy)
	}
	const maxShown = 10
	for i, t := range queue {
		if i == maxShown {
			fmt.Fprintf(&sb, "… e mais %d\n", len(queue)-maxShown)
			break
		}
		fmt.Fprintf(&sb, "%d. **%s** (pedido por %s)\n", i+1, t.Title, t.RequestedBy)
	}
	return strings.TrimSpace(sb.String())
}
