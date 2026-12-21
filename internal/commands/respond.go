package commands

import (
	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

// NoMentions impede que a mensagem notifique alguém (@everyone, cargos,
// usuários). Use em textos gerados por IA ou vindos de usuários.
func NoMentions() *discord.AllowedMentions {
	return &discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{},
		Roles: []snowflake.ID{},
		Users: []snowflake.ID{},
	}
}

// Reply responde à interação com uma mensagem visível para todos.
func Reply(e *events.ApplicationCommandInteractionCreate, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().WithContent(content))
}

// ReplyEphemeral responde com uma mensagem visível só para quem usou o comando.
func ReplyEphemeral(e *events.ApplicationCommandInteractionCreate, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().
		WithContent(content).
		WithFlags(discord.MessageFlagEphemeral))
}

// Defer avisa o Discord que a resposta vai demorar mais de 3 segundos
// (mostra "pensando..."). Depois, use FollowUp para enviar o conteúdo.
func Defer(e *events.ApplicationCommandInteractionCreate) error {
	return e.DeferCreateMessage(false)
}

// FollowUp preenche a resposta de uma interação adiada com Defer.
func FollowUp(e *events.ApplicationCommandInteractionCreate, content string) error {
	_, err := e.Client().Rest.UpdateInteractionResponse(
		e.ApplicationID(),
		e.Token(),
		discord.NewMessageUpdate().WithContent(content).WithAllowedMentions(NoMentions()),
	)
	return err
}
