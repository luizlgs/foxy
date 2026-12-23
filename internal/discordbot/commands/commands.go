package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

type Handler func(e *events.ApplicationCommandInteractionCreate) error

type Command struct {
	Create  discord.ApplicationCommandCreate
	Handler Handler
}

func All() []Command {
	return []Command{}
}
