package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"foxy/internal/ollama/client"
)

var testCatalog = []Action{
	{
		Name:        "tocar_musica",
		Description: "Tocar uma música no canal de voz.",
		Params:      []Param{{Name: "link", Description: "link do YouTube"}},
	},
	{Name: "pular_musica", Description: "Pular a música atual."},
}

func TestAnswerComCatalogo(t *testing.T) {
	f := &fakeLLM{reply: `{"acao":"tocar_musica","parametros":{"link":" https://youtu.be/abc "},"resposta":"Bora!"}`}
	a := New(f, "persona", 1)

	got, err := a.Answer(context.Background(), nil, Turn{Author: "maria", Content: "põe essa https://youtu.be/abc"}, testCatalog)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reply != "Bora!" || got.Action == nil || got.Action.Name != "tocar_musica" || got.Action.Args["link"] != "https://youtu.be/abc" {
		t.Fatalf("resultado = %+v (ação %+v)", got, got.Action)
	}

	// Mensagens: skills, catálogo, pergunta.
	if len(f.got) != 3 || f.got[0].Content != "persona" || f.got[1].Role != client.RoleSystem ||
		!strings.Contains(f.got[1].Content, "- tocar_musica: Tocar uma música no canal de voz. Parâmetros: link (link do YouTube).") {
		t.Errorf("mensagens = %+v", f.got)
	}
	if f.format == nil {
		t.Error("com catálogo deveria mandar o JSON Schema em format")
	}
}

func TestAnswerSemAcao(t *testing.T) {
	f := &fakeLLM{reply: `{"acao":null,"parametros":{"link":null},"resposta":"Canberra!"}`}
	got, err := New(f, "", 1).Answer(context.Background(), nil, Turn{Content: "capital da Austrália?"}, testCatalog)
	if err != nil || got.Action != nil || got.Reply != "Canberra!" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseActionResponseDescartaOQueNaoEstaNoCatalogo(t *testing.T) {
	// Ação inventada: vira conversa normal.
	got, err := parseActionResponse(`{"acao":"banir_usuario","parametros":{},"resposta":"ok"}`, testCatalog)
	if err != nil || got.Action != nil || got.Reply != "ok" {
		t.Errorf("ação desconhecida: %+v, %v", got, err)
	}

	// Parâmetro não declarado na ação é ignorado; vazio também.
	got, err = parseActionResponse(`{"acao":"pular_musica","parametros":{"link":"https://youtu.be/x"},"resposta":""}`, testCatalog)
	if err != nil || got.Action == nil || len(got.Action.Args) != 0 {
		t.Errorf("parâmetro extra: %+v, %v", got.Action, err)
	}
	got, _ = parseActionResponse(`{"acao":"tocar_musica","parametros":{"link":"  "},"resposta":""}`, testCatalog)
	if _, ok := got.Action.Args["link"]; ok {
		t.Error("link vazio deveria ser descartado")
	}

	if _, err := parseActionResponse(`não é json`, testCatalog); err == nil {
		t.Error("esperava erro para JSON inválido")
	}
}

func TestCatalogSchema(t *testing.T) {
	data, err := json.Marshal(catalogSchema(testCatalog))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{
		`"enum":["tocar_musica","pular_musica",null]`,
		`"link":{"type":["string","null"]}`,
		`"required":["acao","parametros","resposta"]`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("schema sem %s:\n%s", want, s)
		}
	}
}
