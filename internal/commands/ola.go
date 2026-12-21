package commands

import (
	"github.com/bwmarrin/discordgo"
)

// Ola cumprimenta um usuário. Exemplo de comando com opção.
func Ola() Command {
	return Command{
		Definition: &discordgo.ApplicationCommand{
			Name:        "ola",
			Description: "Cumprimenta alguém",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionUser,
					Name:        "usuario",
					Description: "Quem cumprimentar",
					Required:    true,
				},
			},
		},
		Handler: func(s *discordgo.Session, i *discordgo.InteractionCreate) error {
			opts := optionMap(i.ApplicationCommandData().Options)
			user := opts["usuario"].UserValue(nil)
			return Reply(s, i, "Olá, "+user.Mention()+"! 👋")
		},
	}
}

// optionMap indexa as opções do comando pelo nome.
func optionMap(opts []*discordgo.ApplicationCommandInteractionDataOption) map[string]*discordgo.ApplicationCommandInteractionDataOption {
	m := make(map[string]*discordgo.ApplicationCommandInteractionDataOption, len(opts))
	for _, o := range opts {
		m[o.Name] = o
	}
	return m
}
