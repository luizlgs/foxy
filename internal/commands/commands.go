// Package commands define os slash commands do bot.
//
// Para criar um comando novo: crie um arquivo neste pacote com uma função
// que retorna um Command e adicione-a em All().
package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

// Handler trata uma interação de comando. Um erro retornado é logado
// e o usuário recebe uma mensagem genérica de falha.
type Handler func(e *events.ApplicationCommandInteractionCreate) error

// Command liga a definição registrada no Discord ao código que a executa.
type Command struct {
	// Create é a definição do comando, ex.: discord.SlashCommandCreate{...}.
	Create  discord.ApplicationCommandCreate
	Handler Handler
}

// All retorna todos os comandos do bot.
//
// Hoje o bot só responde quando é marcado (@Foxy), então a lista está
// vazia. Ela continua sendo registrada ao iniciar para apagar do Discord
// comandos antigos que não existem mais no código.
func All() []Command {
	return []Command{}
}
