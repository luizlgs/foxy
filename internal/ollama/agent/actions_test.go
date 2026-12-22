package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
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
	f := &fakeLLM{reply: `{"worthResponse":true,"acao":"tocar_musica","parametros":{"link":" https://youtu.be/abc "},"resposta":"Bora!"}`}
	got, err := New(f, "persona", 1).Answer(context.Background(), Request{
		Question:  Turn{Author: "maria", Content: "põe essa https://youtu.be/abc"},
		Mentioned: true,
		Catalog:   testCatalog,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Reply != "Bora!" || got.Action == nil || got.Action.Name != "tocar_musica" || got.Action.Args["link"] != "https://youtu.be/abc" {
		t.Fatalf("resultado = %+v (ação %+v)", got, got.Action)
	}
	if !strings.Contains(f.got[1].Content, "- tocar_musica: Tocar uma música no canal de voz. Parâmetros: link (link do YouTube).") {
		t.Errorf("o catálogo deveria ir no prompt: %q", f.got[1].Content)
	}
}

func TestAnswerSemAcao(t *testing.T) {
	f := &fakeLLM{reply: `{"worthResponse":true,"acao":null,"parametros":{"link":null},"resposta":"Canberra!"}`}
	got, err := New(f, "", 1).Answer(context.Background(), Request{Question: Turn{Content: "capital da Austrália?"}, Mentioned: true, Catalog: testCatalog})
	if err != nil || got.Action != nil || got.Reply != "Canberra!" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestMencaoSempreValeResposta(t *testing.T) {
	// Mesmo que o modelo diga false, marcado = responde.
	got, err := parseResponse(`{"worthResponse":false,"resposta":"oi"}`, Request{Mentioned: true})
	if err != nil || !got.WorthResponse || got.Reply != "oi" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestMensagemSeguinte(t *testing.T) {
	// O modelo decide que não é com ele: sem resposta.
	got, err := parseResponse(`{"worthResponse":false,"resposta":"não devia aparecer"}`, Request{})
	if err != nil || got.WorthResponse || got.Reply != "" {
		t.Errorf("não é com ele: %+v, %v", got, err)
	}

	// É com ele: só texto, mesmo que o modelo tente pedir uma ação.
	got, err = parseResponse(`{"worthResponse":true,"acao":"pular_musica","parametros":{},"resposta":"Valeu!"}`,
		Request{Catalog: testCatalog})
	if err != nil || !got.WorthResponse || got.Reply != "Valeu!" || got.Action != nil {
		t.Errorf("é com ele: %+v (ação %+v), %v", got, got.Action, err)
	}

	// Sem o campo: não responde.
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

	got, err = parseResponse(`{"acao":"pular_musica","parametros":{"link":"https://youtu.be/x"},"resposta":""}`, req)
	if err != nil || got.Action == nil || len(got.Action.Args) != 0 {
		t.Errorf("parâmetro extra: %+v, %v", got.Action, err)
	}
	got, _ = parseResponse(`{"acao":"tocar_musica","parametros":{"link":"  "},"resposta":""}`, req)
	if _, ok := got.Action.Args["link"]; ok {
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
		`"link":{"type":["string","null"]}`,
		`"required":["resposta","worthResponse","acao","parametros"]`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("schema com menção sem %s:\n%s", want, s)
		}
	}

	// A ordem importa: "resposta" antes das decisões (o modelo gera nessa
	// ordem e decide melhor depois de escrever).
	if r := strings.Index(s, `"resposta":`); r > strings.Index(s, `"acao":`) || r > strings.Index(s, `"worthResponse":`) {
		t.Errorf("\"resposta\" deveria vir antes de \"worthResponse\" e \"acao\" no schema:\n%s", s)
	}

	// Mensagem seguinte: o modelo escolhe true/false e não há ações.
	s = schemaJSON(t, Request{})
	if !strings.Contains(s, `"worthResponse":{"type":"boolean"}`) || strings.Contains(s, "acao") {
		t.Errorf("schema da mensagem seguinte:\n%s", s)
	}
}
