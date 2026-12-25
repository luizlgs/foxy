package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"foxy/internal/ollama/client"
)

var testCatalog = []Action{
	{
		Name:        "tocar_musica",
		Description: "Tocar uma música no canal de voz.",
		Params:      []Param{{Name: "links", Description: "links do YouTube"}},
	},
	{Name: "pular_musica", Description: "Pular a música atual."},
}

func TestAnswerComCatalogo(t *testing.T) {
	f := &fakeLLM{reply: `{"acao":"tocar_musica","parametros":{"links":[" https://youtu.be/abc ","https://youtu.be/def"]},"resposta":"Bora!"}`}
	got, err := New(f, "persona").Answer(context.Background(), Request{
		Question: Turn{Author: "maria", Content: "põe essa https://youtu.be/abc"},
		Catalog:  testCatalog,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Reply != "Bora!" || got.Action == nil || got.Action.Name != "tocar_musica" || !slices.Equal(got.Action.Args["links"], []string{"https://youtu.be/abc", "https://youtu.be/def"}) {
		t.Fatalf("resultado = %+v (ação %+v)", got, got.Action)
	}
	if !strings.Contains(f.got[1].Content, "- tocar_musica: Tocar uma música no canal de voz. Parâmetros: links (links do YouTube).") {
		t.Errorf("o catálogo deveria ir no prompt: %q", f.got[1].Content)
	}
}

func TestAnswerListaLinksRecentes(t *testing.T) {
	f := &fakeLLM{reply: `{"resposta":"oi","acao":null,"parametros":null}`}
	_, err := New(f, "").Answer(context.Background(), Request{
		Question: Turn{Content: "oi"},
		Catalog:  testCatalog,
		Links:    []Link{{URL: "https://youtu.be/b", Author: "joao"}, {URL: "https://youtu.be/a", Author: "maria"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "1. https://youtu.be/b (de joao)\n2. https://youtu.be/a (de maria)"; !strings.Contains(f.got[1].Content, want) {
		t.Errorf("prompt sem a lista de links:\n%s", f.got[1].Content)
	}
}

func TestSoOFimDoPromptMuda(t *testing.T) {
	history := []Turn{
		{Author: "joao", Content: "https://youtu.be/a"},
		{FromBot: true, Content: "boa"},
	}
	send := func(req Request) []client.Message {
		f := &fakeLLM{reply: `{"resposta":"oi","acao":null,"parametros":null}`}
		if _, err := New(f, "persona").Answer(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		return f.got
	}
	before := send(Request{History: history, Question: Turn{Content: "oi"}, Catalog: testCatalog,
		Links: []Link{{URL: "https://youtu.be/a", Author: "joao"}}})
	after := send(Request{History: append(history, Turn{Author: "ana", Content: "https://youtu.be/b"}), Question: Turn{Content: "e aí"}, Catalog: testCatalog,
		Links: []Link{{URL: "https://youtu.be/b", Author: "ana"}, {URL: "https://youtu.be/a", Author: "joao"}}})

	if len(before) != 6 || len(after) != 7 {
		t.Fatalf("mensagens: %d e %d, esperava 6 e 7", len(before), len(after))
	}
	if !slices.Equal(before[:4], after[:4]) {
		t.Errorf("skills, instruções e histórico antigo deveriam ficar iguais:\n%+v\n%+v", before[:4], after[:4])
	}
	if !strings.HasPrefix(after[5].Content, "# Links recentes") || after[6].Content != "e aí" {
		t.Errorf("os links e a pergunta deveriam ficar no fim: %+v", after[5:])
	}
}

func TestAnswerSemAcao(t *testing.T) {
	f := &fakeLLM{reply: `{"acao":null,"parametros":{"links":null},"resposta":"Canberra!"}`}
	got, err := New(f, "").Answer(context.Background(), Request{Question: Turn{Content: "capital da Austrália?"}, Catalog: testCatalog})
	if err != nil || got.Action != nil || got.Reply != "Canberra!" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseDescartaOQueNaoEstaNoCatalogo(t *testing.T) {
	req := Request{Catalog: testCatalog}

	got, err := parseResponse(`{"acao":"banir_usuario","parametros":{},"resposta":"ok"}`, req)
	if err != nil || got.Action != nil || got.Reply != "ok" {
		t.Errorf("ação desconhecida: %+v, %v", got, err)
	}

	got, err = parseResponse(`{"acao":"pular_musica","parametros":{"links":["https://youtu.be/x"]},"resposta":""}`, req)
	if err != nil || got.Action == nil || len(got.Action.Args) != 0 {
		t.Errorf("parâmetro extra: %+v, %v", got.Action, err)
	}
	got, _ = parseResponse(`{"acao":"tocar_musica","parametros":{"links":["  "]},"resposta":""}`, req)
	if _, ok := got.Action.Args["links"]; ok {
		t.Error("link vazio deveria ser descartado")
	}

	if _, err := parseResponse(`não é json`, req); err == nil {
		t.Error("esperava erro para JSON inválido")
	}
}

func schemaJSON(t *testing.T, req Request) string {
	t.Helper()
	data, err := json.Marshal(responseSchema(req))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestResponseSchema(t *testing.T) {
	s := schemaJSON(t, Request{Catalog: testCatalog})
	for _, want := range []string{
		`"enum":["tocar_musica","pular_musica",null]`,
		`"links":{"items":{"type":"string"},"type":["array","null"]}`,
		`"required":["resposta","acao","parametros"]`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("schema sem %s:\n%s", want, s)
		}
	}

	if r := strings.Index(s, `"resposta":`); r > strings.Index(s, `"acao":`) {
		t.Errorf("\"resposta\" deveria vir antes de \"acao\" no schema:\n%s", s)
	}

	s = schemaJSON(t, Request{})
	if !strings.Contains(s, `"required":["resposta"]`) || strings.Contains(s, "acao") {
		t.Errorf("schema sem catálogo:\n%s", s)
	}
}

func TestParametrosAceitaNull(t *testing.T) {
	req := Request{Catalog: []Action{{Name: "tocar", Params: []Param{{Name: "links"}}}}}

	schema, err := json.Marshal(responseSchema(req))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), `"parametros":{"type":["object","null"]`) {
		t.Errorf("parametros deveria aceitar null: %s", schema)
	}

	res, err := parseResponse(`{"resposta":"oi","acao":null,"parametros":null}`, req)
	if err != nil || res.Reply != "oi" || res.Action != nil {
		t.Errorf("res = %+v, err = %v", res, err)
	}
}
