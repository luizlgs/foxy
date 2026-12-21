package commands

import "github.com/bwmarrin/discordgo"

// Reply responde à interação com uma mensagem visível para todos.
func Reply(s *discordgo.Session, i *discordgo.InteractionCreate, content string) error {
	return respond(s, i, content, 0)
}

// ReplyEphemeral responde com uma mensagem visível só para quem usou o comando.
func ReplyEphemeral(s *discordgo.Session, i *discordgo.InteractionCreate, content string) error {
	return respond(s, i, content, discordgo.MessageFlagsEphemeral)
}

// Defer avisa o Discord que a resposta vai demorar mais de 3 segundos.
// Depois, use FollowUp para enviar o conteúdo.
func Defer(s *discordgo.Session, i *discordgo.InteractionCreate) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
	})
}

// FollowUp preenche a resposta de uma interação adiada com Defer.
func FollowUp(s *discordgo.Session, i *discordgo.InteractionCreate, content string) error {
	_, err := s.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{
		Content: &content,
		// Texto gerado por IA: não deixa notificar ninguém (@everyone, cargos...).
		AllowedMentions: &discordgo.MessageAllowedMentions{},
	})
	return err
}

func respond(s *discordgo.Session, i *discordgo.InteractionCreate, content string, flags discordgo.MessageFlags) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: content,
			Flags:   flags,
		},
	})
}
