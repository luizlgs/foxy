package commands

import (
	"github.com/disgoorg/snowflake/v2"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

func NoMentions() *discord.AllowedMentions {
	return &discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{},
		Roles: []snowflake.ID{},
		Users: []snowflake.ID{},
	}
}

func Reply(e *events.ApplicationCommandInteractionCreate, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().WithContent(content))
}

func ReplyEphemeral(e *events.ApplicationCommandInteractionCreate, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().
		WithContent(content).
		WithFlags(discord.MessageFlagEphemeral))
}

func Defer(e *events.ApplicationCommandInteractionCreate) error {
	return e.DeferCreateMessage(false)
}

func FollowUp(e *events.ApplicationCommandInteractionCreate, content string) error {
	_, err := e.Client().Rest.UpdateInteractionResponse(
		e.ApplicationID(),
		e.Token(),
		discord.NewMessageUpdate().WithContent(content).WithAllowedMentions(NoMentions()),
	)
	return err
}
