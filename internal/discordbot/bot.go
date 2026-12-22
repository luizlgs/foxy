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
	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/config"
	"foxy/internal/discordbot/commands"
	"foxy/internal/ollama/agent"
)

// Bot é o bot conectado ao Discord.
type Bot struct {
	client   *dbot.Client
	guildID  snowflake.ID // 0 = comandos globais
	commands map[string]commands.Command
	ai       *agent.Assistant
	// historySize é quantas mensagens anteriores do canal vão como contexto.
	historySize int
	log         *slog.Logger
}

// New cria o bot, mas ainda não conecta.
func New(cfg config.Config, cmds []commands.Command, ai *agent.Assistant, log *slog.Logger) (*Bot, error) {
	b := &Bot{
		guildID:     cfg.GuildID,
		commands:    make(map[string]commands.Command, len(cmds)),
		ai:          ai,
		historySize: cfg.HistorySize,
		log:         log,
	}
	for _, c := range cmds {
		b.commands[c.Create.CommandName()] = c
	}

	client, err := disgo.New(cfg.Token,
		dbot.WithLogger(log),
		// Nenhuma intent privilegiada: mensagens que marcam o bot chegam com o
		// texto mesmo sem a intent Message Content.
		dbot.WithGatewayConfigOpts(gateway.WithIntents(
			gateway.IntentGuilds,
			gateway.IntentGuildMessages,
		)),
		// Cada evento roda na sua própria goroutine: uma menção esperando a IA
		// não trava as outras.
		dbot.WithEventManagerConfigOpts(dbot.WithAsyncEventsEnabled()),
		// Guarda os cargos dos servidores: o Discord cria um cargo com o nome
		// do bot, e quem escolhe esse cargo no autocomplete do @ marca o cargo
		// em vez do usuário. Precisamos dos cargos para reconhecer esse caso.
		dbot.WithCacheConfigOpts(cache.WithCaches(cache.FlagRoles)),
		dbot.WithEventListenerFunc(b.onReady),
		dbot.WithEventListenerFunc(b.onGuildMessageCreate),
		dbot.WithEventListenerFunc(b.onCommand),
	)
	if err != nil {
		return nil, fmt.Errorf("criando cliente do Discord: %w", err)
	}
	b.client = client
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

// Close desconecta do Discord.
func (b *Bot) Close(ctx context.Context) {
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

// selfID devolve o ID do usuário do bot. Vem do cache (preenchido no Ready);
// antes disso, usa o ID tirado do token, que para bots é o mesmo.
func selfID(c *dbot.Client) snowflake.ID {
	if id := c.ID(); id != 0 {
		return id
	}
	return c.ApplicationID
}
