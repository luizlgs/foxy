// Package commands define os slash commands do bot.
//
// Para criar um comando novo: crie um arquivo neste pacote com uma função
// que retorna um Command e adicione-a em All().
package commands

import "github.com/bwmarrin/discordgo"

// Handler trata uma interação de comando. Um erro retornado é logado
// e o usuário recebe uma mensagem genérica de falha.
type Handler func(s *discordgo.Session, i *discordgo.InteractionCreate) error

// Command liga a definição registrada no Discord ao código que a executa.
type Command struct {
	Definition *discordgo.ApplicationCommand
	Handler    Handler
}

// All retorna todos os comandos do bot.
func All() []Command {
	return []Command{
		Ping(),
		Ola(),
	}
}
