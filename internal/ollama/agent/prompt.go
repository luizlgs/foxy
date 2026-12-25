package agent

import (
	_ "embed"
	"fmt"
	"strings"
	"text/template"
)

//go:embed prompt.md
var promptText string

//go:embed links.md
var linksText string

var (
	promptTemplate = parseTemplate("prompt.md", promptText)
	linksTemplate  = parseTemplate("links.md", linksText)
)

func parseTemplate(name, text string) *template.Template {
	return template.Must(template.New(name).Funcs(template.FuncMap{
		"inc": func(i int) int { return i + 1 },
	}).Parse(text))
}

func render(t *template.Template, req Request) (string, error) {
	var sb strings.Builder
	if err := t.Execute(&sb, req); err != nil {
		return "", fmt.Errorf("montando %s: %w", t.Name(), err)
	}
	return strings.TrimSpace(sb.String()), nil
}
