package commands

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
)

// Ping responde com a latência do gateway.
func Ping() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "ping",
			Description: "Responde pong com a latência do bot",
		},
		Handler: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			return Reply(s, i, fmt.Sprintf("pong 🏓 (%dms)", s.HeartbeatLatency().Milliseconds()))
		},
	}
}
