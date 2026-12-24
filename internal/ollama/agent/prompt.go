package agent

import (
	_ "embed"
	"fmt"
	"strings"
	"text/template"
)

//go:embed prompt.md
var promptText string

var promptTemplate = template.Must(template.New("prompt.md").Funcs(template.FuncMap{
	"inc": func(i int) int { return i + 1 },
}).Parse(promptText))

func responsePrompt(req Request) (string, error) {
	var sb strings.Builder
	if err := promptTemplate.Execute(&sb, req); err != nil {
		return "", fmt.Errorf("montando o prompt: %w", err)
	}
	return strings.TrimSpace(sb.String()), nil
}
