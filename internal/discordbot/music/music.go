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
)

// downloadTimeout é quanto esperamos o yt-dlp baixar uma música.
const downloadTimeout = 3 * time.Minute

// Action é um comando de música pedido numa menção.
type Action int

const (
	ActionNone Action = iota
	ActionPlay
	ActionSkip
	ActionStop
	ActionQueue
)

// mentionToken casa menções de usuário (<@123>, <@!123>) e de cargo (<@&123>).
var mentionToken = regexp.MustCompile(`<@[!&]?\d+>`)

var (
	playWords  = map[string]bool{"toca": true, "tocar": true, "toque": true, "play": true}
	skipWords  = map[string]bool{"pula": true, "pular": true, "skip": true, "proxima": true, "próxima": true}
	stopWords  = map[string]bool{"para": true, "parar": true, "stop": true, "sai": true, "sair": true}
	queueWords = map[string]bool{"fila": true, "queue": true}
)

// ParseAction reconhece comandos de música no texto de uma menção:
//
//	@Foxy toca <link>   @Foxy pula   @Foxy para   @Foxy fila
//
// Em "toca", o link pode estar em qualquer lugar da mensagem ("toca essa
// <link>"); sem link, só "toca" sozinho vale (para explicar o uso) e o resto
// ("toca algo animado") fica para a IA. "pula", "para" e "fila" só valem
// sozinhos, para não confundir com conversa ("@Foxy para de falar" vai para
// a IA). Devolve o argumento (o link, para ActionPlay).
func ParseAction(content string) (Action, string) {
	fields := strings.Fields(mentionToken.ReplaceAllString(content, " "))
	if len(fields) == 0 {
		return ActionNone, ""
	}
	word := strings.ToLower(strings.TrimRight(fields[0], ",.!?:"))

	switch {
	case playWords[word]:
		if urls := FindURLs(strings.Join(fields[1:], " ")); len(urls) > 0 {
			return ActionPlay, urls[0]
		}
		if len(fields) == 1 {
			return ActionPlay, ""
		}
		return ActionNone, ""
	case len(fields) > 1:
		return ActionNone, ""
	case skipWords[word]:
		return ActionSkip, ""
	case stopWords[word]:
		return ActionStop, ""
	case queueWords[word]:
		return ActionQueue, ""
	}
	return ActionNone, ""
}

// Commands executa os comandos de música pedidos no Discord.
type Commands struct {
	Manager    *Manager
	Downloader Downloader
	Log        *slog.Logger
}

// Handle executa a ação e devolve a resposta para o canal. requester é o
// nome de quem pediu (aparece na fila).
func (c *Commands) Handle(e *events.GuildMessageCreate, requester string, action Action, arg string) string {
	switch action {
	case ActionPlay:
		return c.play(e, requester, arg)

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

// play baixa a música e coloca na fila.
func (c *Commands) play(e *events.GuildMessageCreate, requester, arg string) string {
	if arg == "" {
		return "Manda o link junto: `@Foxy toca https://music.youtube.com/watch?v=...`"
	}
	link, err := NormalizeURL(arg)
	if err != nil {
		c.Log.Info("link recusado", "link", arg)
		return "Esse link não rola 😕 Só aceito links do YouTube ou YouTube Music."
	}

	// O bot entra no canal de voz de quem pediu.
	vs, ok := e.Client().Caches.VoiceState(e.GuildID, e.Message.Author.ID)
	if !ok || vs.ChannelID == nil {
		return "Entra num canal de voz primeiro 🎧"
	}

	log := c.Log.With("canal", e.ChannelID, "usuario", e.Message.Author.Username)
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	start := time.Now()
	track, err := c.Downloader.Download(ctx, link)
	if err != nil {
		log.Error("erro ao baixar música", "link", link, "erro", err)
		return "Não consegui baixar essa música 😕 Ela pode ser privada, longa demais ou estar indisponível."
	}
	track.RequestedBy = requester
	log.Info("música baixada", "musica", track.Title, "duracao", time.Since(start).Round(time.Millisecond))

	pos, err := c.Manager.Enqueue(e.GuildID, *vs.ChannelID, track)
	if err != nil {
		track.Cleanup()
		log.Error("erro ao entrar no canal de voz", "canal_voz", *vs.ChannelID, "erro", err)
		return "Não consegui entrar no canal de voz 😕 Confere se eu tenho as permissões **Conectar** e **Falar**."
	}
	if pos == 0 {
		return fmt.Sprintf("🎶 Tocando agora: **%s**", track.Title)
	}
	return fmt.Sprintf("➕ Na fila (#%d): **%s**", pos, track.Title)
}

// formatQueue monta a mensagem da fila (até 10 próximas).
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
