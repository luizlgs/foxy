// Package config carrega a configuração do bot a partir de variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Config reúne tudo que o bot precisa para iniciar.
type Config struct {
	// Token do bot (sem o prefixo "Bot ").
	Token string
	// GuildID, se preenchido, registra os comandos só nesse servidor
	// (aparecem na hora). Vazio = comandos globais.
	GuildID string
}

// Load lê a configuração do ambiente.
//
// O token vem de DISCORD_TOKEN; se estiver vazio, é lido do arquivo
// indicado em DISCORD_TOKEN_FILE (padrão: token.txt).
func Load() (Config, error) {
	token := strings.TrimSpace(os.Getenv("DISCORD_TOKEN"))
	if token == "" {
		path := os.Getenv("DISCORD_TOKEN_FILE")
		if path == "" {
			path = "token.txt"
		}
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("lendo token de %s: %w", path, err)
		}
		token = strings.TrimSpace(string(data))
	}
	token = strings.TrimPrefix(token, "Bot ")

	if token == "" {
		return Config{}, errors.New("token não encontrado: defina DISCORD_TOKEN ou crie token.txt")
	}

	return Config{
		Token:   token,
		GuildID: strings.TrimSpace(os.Getenv("DISCORD_GUILD_ID")),
	}, nil
}
