// Package bot gerencia a conexão com o Discord e despacha as interações
// para os comandos.
package bot

import (
	"fmt"
	"log/slog"

	"github.com/bwmarrin/discordgo"

	"foxy/internal/assistant"
	"foxy/internal/commands"
	"foxy/internal/config"
)

// Bot é o bot conectado ao Discord.
type Bot struct {
	session  *discordgo.Session
	guildID  string
	commands map[string]commands.Command
	ai       *assistant.Assistant
	// historySize é quantas mensagens anteriores do canal vão como contexto.
	historySize int
	log         *slog.Logger
}

// New cria o bot, mas ainda não conecta.
func New(cfg config.Config, cmds []commands.Command, ai *assistant.Assistant, log *slog.Logger) (*Bot, error) {
	s, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("criando sessão: %w", err)
	}
	// Nenhuma intent privilegiada: mensagens que marcam o bot chegam com o
	// texto mesmo sem a intent Message Content.
	s.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	b := &Bot{
		session:     s,
		guildID:     cfg.GuildID,
		commands:    make(map[string]commands.Command, len(cmds)),
		ai:          ai,
		historySize: cfg.HistorySize,
		log:         log,
	}
	for _, c := range cmds {
		b.commands[c.Definition.Name] = c
	}

	s.AddHandler(b.onReady)
	s.AddHandler(b.onInteraction)
	s.AddHandler(b.onMessageCreate)
	return b, nil
}

// Start conecta ao gateway e registra os comandos.
func (b *Bot) Start() error {
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("conectando ao gateway: %w", err)
	}
	if err := b.registerCommands(); err != nil {
		b.session.Close()
		return err
	}
	return nil
}

// Close desconecta do Discord.
func (b *Bot) Close() error {
	return b.session.Close()
}

// registerCommands sobrescreve os comandos registrados no Discord com os
// definidos no código: cria os novos, atualiza os alterados e remove os
// que não existem mais.
func (b *Bot) registerCommands() error {
	defs := make([]*discordgo.ApplicationCommand, 0, len(b.commands))
	for _, c := range b.commands {
		defs = append(defs, c.Definition)
	}

	appID := b.session.State.User.ID
	if _, err := b.session.ApplicationCommandBulkOverwrite(appID, b.guildID, defs); err != nil {
		return fmt.Errorf("registrando comandos: %w", err)
	}

	scope := "globais"
	if b.guildID != "" {
		scope = "no servidor " + b.guildID
	}
	b.log.Info("comandos registrados", "quantidade", len(defs), "escopo", scope)
	return nil
}

func (b *Bot) onReady(_ *discordgo.Session, r *discordgo.Ready) {
	b.log.Info("conectado", "usuario", r.User.String(), "servidores", len(r.Guilds))
}

func (b *Bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	name := i.ApplicationCommandData().Name
	cmd, ok := b.commands[name]
	if !ok {
		b.log.Warn("comando desconhecido", "comando", name)
		return
	}

	log := b.log.With("comando", name, "usuario", interactionUser(i))

	defer func() {
		if r := recover(); r != nil {
			log.Error("panic no comando", "panic", r)
			b.replyError(s, i)
		}
	}()

	if err := cmd.Handler(s, i); err != nil {
		log.Error("erro no comando", "erro", err)
		b.replyError(s, i)
		return
	}
	log.Debug("comando executado")
}

// replyError avisa o usuário que algo deu errado. Tenta responder; se a
// interação já tiver sido confirmada (ex.: após Defer), substitui o
// "pensando..." pela mensagem de erro.
func (b *Bot) replyError(s *discordgo.Session, i *discordgo.InteractionCreate) {
	const msg = "❌ Algo deu errado ao executar esse comando. Tenta de novo daqui a pouco."
	if err := commands.ReplyEphemeral(s, i, msg); err == nil {
		return
	}
	if err := commands.FollowUp(s, i, msg); err != nil {
		b.log.Error("não consegui avisar o usuário do erro", "erro", err)
	}
}

func interactionUser(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.String()
	}
	if i.User != nil {
		return i.User.String()
	}
	return ""
}
