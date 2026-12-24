package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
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
	f := &fakeLLM{reply: `{"worthResponse":true,"acao":"tocar_musica","parametros":{"links":[" https://youtu.be/abc ","https://youtu.be/def"]},"resposta":"Bora!"}`}
	got, err := New(f, "persona", 1).Answer(context.Background(), Request{
		Question:  Turn{Author: "maria", Content: "põe essa https://youtu.be/abc"},
		Mentioned: true,
		Catalog:   testCatalog,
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
	f := &fakeLLM{reply: `{"resposta":"oi","worthResponse":true,"acao":null,"parametros":null}`}
	_, err := New(f, "", 1).Answer(context.Background(), Request{
		Question:  Turn{Content: "oi"},
		Mentioned: true,
		Catalog:   testCatalog,
		Links:     []Link{{URL: "https://youtu.be/b", Author: "joao"}, {URL: "https://youtu.be/a", Author: "maria"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "1. https://youtu.be/b (de joao)\n2. https://youtu.be/a (de maria)"; !strings.Contains(f.got[0].Content, want) {
		t.Errorf("prompt sem a lista de links:\n%s", f.got[0].Content)
	}
}

func TestAnswerSemAcao(t *testing.T) {
	f := &fakeLLM{reply: `{"worthResponse":true,"acao":null,"parametros":{"links":null},"resposta":"Canberra!"}`}
	got, err := New(f, "", 1).Answer(context.Background(), Request{Question: Turn{Content: "capital da Austrália?"}, Mentioned: true, Catalog: testCatalog})
	if err != nil || got.Action != nil || got.Reply != "Canberra!" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestMencaoSempreValeResposta(t *testing.T) {
	got, err := parseResponse(`{"worthResponse":false,"resposta":"oi"}`, Request{Mentioned: true})
	if err != nil || !got.WorthResponse || got.Reply != "oi" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestMensagemSeguinte(t *testing.T) {
	got, err := parseResponse(`{"worthResponse":false,"resposta":"não devia aparecer"}`, Request{})
	if err != nil || got.WorthResponse || got.Reply != "" {
		t.Errorf("não é com ele: %+v, %v", got, err)
	}

	got, err = parseResponse(`{"worthResponse":true,"acao":"pular_musica","parametros":{},"resposta":"Valeu!"}`,
		Request{Catalog: testCatalog})
	if err != nil || !got.WorthResponse || got.Reply != "Valeu!" || got.Action == nil || got.Action.Name != "pular_musica" {
		t.Errorf("é com ele: %+v (ação %+v), %v", got, got.Action, err)
	}

	got, err = parseResponse(`{"worthResponse":false,"acao":"pular_musica","parametros":null,"resposta":"ok"}`,
		Request{Catalog: testCatalog})
	if err != nil || got.WorthResponse || got.Action != nil {
		t.Errorf("não é com ele, não deveria agir: %+v, %v", got, err)
	}

	if got, _ := parseResponse(`{"resposta":"oi"}`, Request{}); got.WorthResponse {
		t.Error("sem worthResponse não deveria responder")
	}
}

func TestAnswerMensagemSeguinteSemResposta(t *testing.T) {
	f := &fakeLLM{reply: `{"worthResponse":false,"resposta":""}`}
	got, err := New(f, "", 1).Answer(context.Background(), Request{Question: Turn{Content: "joao: kkkk"}})
	if err != nil || got.WorthResponse {
		t.Fatalf("got %+v, %v", got, err)
	}
	if !strings.Contains(f.got[0].Content, "NÃO te marcou") {
		t.Errorf("o prompt deveria explicar que a mensagem não marcou o bot: %q", f.got[0].Content)
	}
}

func TestParseDescartaOQueNaoEstaNoCatalogo(t *testing.T) {
	req := Request{Mentioned: true, Catalog: testCatalog}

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
	s := schemaJSON(t, Request{Mentioned: true, Catalog: testCatalog})
	for _, want := range []string{
		`"worthResponse":{"type":"boolean","enum":[true]}`,
		`"enum":["tocar_musica","pular_musica",null]`,
		`"links":{"items":{"type":"string"},"type":["array","null"]}`,
		`"required":["resposta","worthResponse","acao","parametros"]`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("schema com menção sem %s:\n%s", want, s)
		}
	}

	if r := strings.Index(s, `"resposta":`); r > strings.Index(s, `"acao":`) || r > strings.Index(s, `"worthResponse":`) {
		t.Errorf("\"resposta\" deveria vir antes de \"worthResponse\" e \"acao\" no schema:\n%s", s)
	}

	s = schemaJSON(t, Request{})
	if !strings.Contains(s, `"worthResponse":{"type":"boolean"}`) || strings.Contains(s, "acao") {
		t.Errorf("schema da mensagem seguinte:\n%s", s)
	}
}

func TestParametrosAceitaNull(t *testing.T) {
	req := Request{Mentioned: true, Catalog: []Action{{Name: "tocar", Params: []Param{{Name: "links"}}}}}

	schema, err := json.Marshal(responseSchema(req))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), `"parametros":{"type":["object","null"]`) {
		t.Errorf("parametros deveria aceitar null: %s", schema)
	}

	res, err := parseResponse(`{"resposta":"oi","worthResponse":true,"acao":null,"parametros":null}`, req)
	if err != nil || res.Reply != "oi" || res.Action != nil {
		t.Errorf("res = %+v, err = %v", res, err)
	}
}

func TestPromptQuandoCitamONome(t *testing.T) {
	const aviso = "Ela cita seu nome, mas isso não basta"
	for _, c := range []struct {
		name string
		req  Request
		want bool
	}{
		{"citou o nome", Request{Named: true, Catalog: testCatalog}, true},
		{"mensagem seguinte", Request{Catalog: testCatalog}, false},
		{"marcou", Request{Mentioned: true, Named: true, Catalog: testCatalog}, false},
	} {
		got, err := responsePrompt(c.req)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(got, aviso) != c.want {
			t.Errorf("%s: aviso no prompt = %v, esperava %v", c.name, !c.want, c.want)
		}
	}
}
