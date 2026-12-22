// Package config carrega a configuração do bot a partir de variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/disgoorg/snowflake/v2"
)

// Config reúne tudo que o bot precisa para iniciar.
type Config struct {
	// Token do bot (sem o prefixo "Bot ").
	Token string
	// GuildID, se preenchido, registra os comandos só nesse servidor
	// (aparecem na hora). 0 (DISCORD_GUILD_ID vazio) = comandos globais.
	GuildID snowflake.ID

	// Configuração da IA (Ollama).
	OllamaURL   string // OLLAMA_URL, padrão http://localhost:11434
	OllamaModel string // OLLAMA_MODEL, padrão gemma4:12b
	OllamaThink bool   // OLLAMA_THINK: liga o modo de raciocínio (mais lento)
	// HistorySize é quantas mensagens anteriores do canal vão como contexto
	// (BOT_HISTORY, padrão 10; 0 desliga).
	HistorySize int

	// MusicDir é onde as músicas baixadas ficam enquanto tocam (MUSIC_DIR,
	// padrão: uma pasta "foxy-musicas" na pasta temporária do sistema).
	MusicDir string

	// Skills são os .md da pasta BOT_SKILLS_DIR (padrão "skills"), incluindo
	// a personalidade. Juntas viram o prompt de sistema do modelo.
	Skills Skills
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

	think, err := envBool("OLLAMA_THINK", false)
	if err != nil {
		return Config{}, err
	}
	history, err := envInt("BOT_HISTORY", 10)
	if err != nil {
		return Config{}, err
	}
	if history < 0 || history > 100 {
		return Config{}, fmt.Errorf("BOT_HISTORY deve estar entre 0 e 100, veio %d", history)
	}

	var guildID snowflake.ID
	if v := strings.TrimSpace(os.Getenv("DISCORD_GUILD_ID")); v != "" {
		if guildID, err = snowflake.Parse(v); err != nil {
			return Config{}, fmt.Errorf("DISCORD_GUILD_ID inválido (%q): use o ID numérico do servidor", v)
		}
	}

	skills, err := LoadSkills(envOr("BOT_SKILLS_DIR", "skills"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		Token:       token,
		GuildID:     guildID,
		OllamaURL:   envOr("OLLAMA_URL", "http://localhost:11434"),
		OllamaModel: envOr("OLLAMA_MODEL", "gemma4:26b"),
		OllamaThink: think,
		HistorySize: history,
		Skills:      skills,
		MusicDir:    envOr("MUSIC_DIR", filepath.Join(os.TempDir(), "foxy-musicas")),
	}, nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) (bool, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s inválido (%q): use true ou false", key, v)
	}
	return b, nil
}

func envInt(key string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s inválido (%q): use um número", key, v)
	}
	return n, nil
}
