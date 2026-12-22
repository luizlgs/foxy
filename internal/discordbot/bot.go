// Package discordbot gerencia a conexão com o Discord e despacha os eventos
// (menções e slash commands).
package discordbot

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/disgoorg/disgo"
	dbot "github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/snowflake/v2"
	"github.com/thomas-vilte/dave-go/session"

	"foxy/internal/config"
	"foxy/internal/discordbot/commands"
	"foxy/internal/discordbot/mentions"
	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

// Bot é o bot conectado ao Discord.
type Bot struct {
	client   *dbot.Client
	guildID  snowflake.ID // 0 = comandos globais
	commands map[string]commands.Command
	music    *music.Manager
	log      *slog.Logger
}

// New cria o bot, mas ainda não conecta.
func New(cfg config.Config, cmds []commands.Command, ai *agent.Assistant, log *slog.Logger) (*Bot, error) {
	b := &Bot{
		guildID:  cfg.GuildID,
		commands: make(map[string]commands.Command, len(cmds)),
		log:      log,
	}
	for _, c := range cmds {
		b.commands[c.Create.CommandName()] = c
	}

	client, err := disgo.New(cfg.Token,
		dbot.WithLogger(log),
		dbot.WithGatewayConfigOpts(gateway.WithIntents(
			gateway.IntentGuilds,
			gateway.IntentGuildMessages,
			// Privilegiada: precisa estar ativada no Developer Portal (Bot >
			// Privileged Gateway Intents > Message Content). Sem ela o Discord
			// esconde o texto de quem marca o CARGO do bot (só libera quando
			// marcam o usuário), e o bot não consegue responder.
			gateway.IntentMessageContent,
			// Para saber em qual canal de voz está quem pediu uma música.
			gateway.IntentGuildVoiceStates,
		)),
		// Cada evento roda na sua própria goroutine: uma menção esperando a IA
		// não trava as outras.
		dbot.WithEventManagerConfigOpts(dbot.WithAsyncEventsEnabled()),
		// Guarda os cargos dos servidores: o Discord cria um cargo com o nome
		// do bot, e quem escolhe esse cargo no autocomplete do @ marca o cargo
		// em vez do usuário. Precisamos dos cargos para reconhecer esse caso.
		dbot.WithCacheConfigOpts(cache.WithCaches(cache.FlagRoles, cache.FlagVoiceStates)),
		// Voz com criptografia de ponta a ponta (DAVE), obrigatória no Discord
		// desde março de 2026. dave-go é uma implementação em Go puro.
		dbot.WithVoiceManagerConfigOpts(
			voice.WithDaveSessionCreateFunc(session.CreateFunc()),
			voice.WithDaveSessionLogger(log),
		),
		dbot.WithEventListenerFunc(b.onReady),
		dbot.WithEventListenerFunc(b.onCommand),
	)
	if err != nil {
		return nil, fmt.Errorf("criando cliente do Discord: %w", err)
	}
	b.client = client

	// Música: precisa do VoiceManager, que só existe depois de criar o cliente.
	musicLog := log.With("modulo", "musica")
	b.music = music.NewManager(
		func(guildID snowflake.ID) music.VoiceConn { return client.VoiceManager.CreateConn(guildID) },
		// A conexão vale enquanto for a que a disgo tem para o servidor; ela é
		// descartada quando alguém desconecta o bot do canal.
		func(guildID snowflake.ID, conn music.VoiceConn) bool {
			cur := client.VoiceManager.GetConn(guildID)
			return cur != nil && music.VoiceConn(cur) == conn
		},
		music.FFmpegStream,
		music.DefaultIdleTimeout,
		musicLog,
	)
	downloader := music.Downloader{Dir: cfg.MusicDir, MaxFileSize: "100M"}
	downloader.CleanLeftovers()

	// Menções (@Foxy): comandos de música ou conversa com a IA. Registrado
	// antes de conectar, então não perde nenhum evento.
	mentionHandler := mentions.New(ai,
		&music.Commands{Manager: b.music, Downloader: downloader, Log: musicLog},
		cfg.HistorySize, log)
	client.AddEventListeners(
		dbot.NewListenerFunc(mentionHandler.OnGuildMessageCreate),
		dbot.NewListenerFunc(b.onGuildVoiceLeave),
	)
	return b, nil
}

// Start registra os comandos e conecta ao gateway.
func (b *Bot) Start(ctx context.Context) error {
	if err := b.registerCommands(); err != nil {
		return err
	}
	if err := b.client.OpenGateway(ctx); err != nil {
		return fmt.Errorf("conectando ao gateway: %w", err)
	}
	return nil
}

// Close para as músicas e desconecta do Discord.
func (b *Bot) Close(ctx context.Context) {
	b.music.Close()
	b.client.Close(ctx)
}

// registerCommands sobrescreve os comandos registrados no Discord com os
// definidos no código: cria os novos, atualiza os alterados e remove os
// que não existem mais.
func (b *Bot) registerCommands() error {
	// Slice vazio (e não nil) para enviar [] e apagar comandos antigos.
	defs := make([]discord.ApplicationCommandCreate, 0, len(b.commands))
	for _, c := range b.commands {
		defs = append(defs, c.Create)
	}

	appID := b.client.ApplicationID
	var err error
	scope := "globais"
	if b.guildID != 0 {
		scope = "no servidor " + b.guildID.String()
		_, err = b.client.Rest.SetGuildCommands(appID, b.guildID, defs)
	} else {
		_, err = b.client.Rest.SetGlobalCommands(appID, defs)
	}
	if err != nil {
		return fmt.Errorf("registrando comandos: %w", err)
	}
	b.log.Info("comandos registrados", "quantidade", len(defs), "escopo", scope)
	return nil
}

func (b *Bot) onReady(e *events.Ready) {
	b.log.Info("conectado", "usuario", e.User.Username, "servidores", len(e.Guilds))
}

// onGuildVoiceLeave libera o player de música quando o bot sai de um canal
// de voz por fora (alguém o desconectou), para o próximo pedido entrar de novo.
func (b *Bot) onGuildVoiceLeave(e *events.GuildVoiceLeave) {
	if e.VoiceState.UserID != e.Client().ID() {
		return
	}
	b.music.CheckConnection(e.VoiceState.GuildID)
}

func (b *Bot) onCommand(e *events.ApplicationCommandInteractionCreate) {
	name := e.Data.CommandName()
	cmd, ok := b.commands[name]
	if !ok {
		b.log.Warn("comando desconhecido", "comando", name)
		return
	}

	log := b.log.With("comando", name, "usuario", e.User().Username)

	defer func() {
		if r := recover(); r != nil {
			log.Error("panic no comando", "panic", r)
			b.replyError(e)
		}
	}()

	if err := cmd.Handler(e); err != nil {
		log.Error("erro no comando", "erro", err)
		b.replyError(e)
		return
	}
	log.Debug("comando executado")
}

// replyError avisa o usuário que algo deu errado. Tenta responder; se a
// interação já tiver sido confirmada (ex.: após Defer), substitui o
// "pensando..." pela mensagem de erro.
func (b *Bot) replyError(e *events.ApplicationCommandInteractionCreate) {
	const msg = "❌ Algo deu errado ao executar esse comando. Tenta de novo daqui a pouco."
	if err := commands.ReplyEphemeral(e, msg); err == nil {
		return
	}
	if err := commands.FollowUp(e, msg); err != nil {
		b.log.Error("não consegui avisar o usuário do erro", "erro", err)
	}
}
