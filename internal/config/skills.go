package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const skillSeparator = "\n\n---\n\n"

type Skills struct {
	Names  []string
	Prompt string
}

func LoadSkills(dir string) (Skills, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Skills{}, fmt.Errorf("pasta de skills %q não existe (rode o bot da raiz do projeto ou ajuste BOT_SKILLS_DIR)", dir)
		}
		return Skills{}, fmt.Errorf("lendo pasta de skills %q: %w", dir, err)
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var (
		loaded []string
		parts  []string
	)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return Skills{}, fmt.Errorf("lendo skill %s: %w", name, err)
		}
		content := strings.TrimSpace(string(data))
		if content == "" {
			continue
		}
		loaded = append(loaded, name)
		parts = append(parts, content)
	}

	if len(loaded) == 0 {
		return Skills{}, fmt.Errorf("nenhuma skill (.md) encontrada em %q: crie ao menos a de personalidade", dir)
	}
	return Skills{Names: loaded, Prompt: strings.Join(parts, skillSeparator)}, nil
}
