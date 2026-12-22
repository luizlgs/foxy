package agent

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"foxy/internal/ollama/client"
)

type fakeLLM struct {
	got    []client.Message
	format any
	reply  string
}

func (f *fakeLLM) Chat(_ context.Context, msgs []client.Message, format any) (string, error) {
	f.got, f.format = msgs, format
	return f.reply, nil
}

func TestAnswerBuildsConversation(t *testing.T) {
	f := &fakeLLM{reply: `{"worthResponse":true,"resposta":"beleza"}`}
	a := New(f, "persona", 1)

	got, err := a.Answer(context.Background(), Request{
		History: []Turn{
			{Author: "joao", Content: "que horas é o jogo?"},
			{FromBot: true, Content: "21h"},
		},
		Question:  Turn{Author: "maria", Content: "valeu"},
		Mentioned: true,
	})
	if err != nil || got.Reply != "beleza" || !got.WorthResponse || got.Action != nil {
		t.Fatalf("got %+v, %v", got, err)
	}

	// skills, formato da resposta, histórico, pergunta.
	if len(f.got) != 5 {
		t.Fatalf("mensagens = %+v", f.got)
	}
	if f.got[0] != (client.Message{Role: client.RoleSystem, Content: "persona"}) {
		t.Errorf("msg 0 = %+v", f.got[0])
	}
	if f.got[1].Role != client.RoleSystem || !strings.Contains(f.got[1].Content, "# Formato da resposta") {
		t.Errorf("msg 1 deveria explicar o formato: %+v", f.got[1])
	}
	want := []client.Message{
		{Role: client.RoleUser, Content: "joao: que horas é o jogo?"},
		{Role: client.RoleAssistant, Content: "21h"},
		{Role: client.RoleUser, Content: "maria: valeu"},
	}
	for i, w := range want {
		if f.got[i+2] != w {
			t.Errorf("msg %d = %+v, want %+v", i+2, f.got[i+2], w)
		}
	}
	if f.format == nil {
		t.Error("deveria mandar o JSON Schema em format")
	}
}

func TestAnswerTruncates(t *testing.T) {
	long := strings.Repeat("é", 3000)
	a := New(&fakeLLM{reply: `{"worthResponse":true,"resposta":"` + long + `"}`}, "", 1)
	got, err := a.Answer(context.Background(), Request{Question: Turn{Content: "x"}, Mentioned: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got.Reply); n > MaxMessageLen {
		t.Errorf("tamanho = %d", n)
	}
}

func TestAnswerEmpty(t *testing.T) {
	a := New(&fakeLLM{reply: `{"worthResponse":true,"resposta":""}`}, "", 1)
	if _, err := a.Answer(context.Background(), Request{Question: Turn{Content: "x"}, Mentioned: true}); err == nil {
		t.Error("esperava erro para resposta vazia")
	}
}
