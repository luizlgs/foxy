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

	preloaded  [][]client.Message
	preloadErr error
}

func (f *fakeLLM) Preload(_ context.Context, msgs []client.Message) error {
	f.preloaded = append(f.preloaded, msgs)
	return f.preloadErr
}

func (f *fakeLLM) Chat(_ context.Context, msgs []client.Message, format any) (string, error) {
	f.got, f.format = msgs, format
	return f.reply, nil
}

func TestAnswerBuildsConversation(t *testing.T) {
	f := &fakeLLM{reply: `{"resposta":"beleza"}`}
	a := New(f, "persona")

	got, err := a.Answer(context.Background(), Request{
		History: []Turn{
			{Author: "joao", Content: "que horas é o jogo?"},
			{FromBot: true, Content: "21h"},
		},
		Question: Turn{Author: "maria", Content: "valeu"},
	})
	if err != nil || got.Reply != "beleza" || got.Action != nil {
		t.Fatalf("got %+v, %v", got, err)
	}

	if len(f.got) != 5 {
		t.Fatalf("mensagens = %+v", f.got)
	}
	if f.got[0] != (client.Message{Role: client.RoleSystem, Content: "persona"}) {
		t.Errorf("msg 0 = %+v", f.got[0])
	}
	if f.got[1].Role != client.RoleSystem || !strings.Contains(f.got[1].Content, "# Contrato da resposta") {
		t.Errorf("as instruções deveriam vir antes do histórico, para o cache do modelo valer: %+v", f.got[1])
	}
	want := map[int]client.Message{
		2: {Role: client.RoleUser, Content: "joao: que horas é o jogo?"},
		3: {Role: client.RoleAssistant, Content: "21h"},
		4: {Role: client.RoleUser, Content: "maria: valeu"},
	}
	for i, w := range want {
		if f.got[i] != w {
			t.Errorf("msg %d = %+v, want %+v", i, f.got[i], w)
		}
	}
	if f.format == nil {
		t.Error("deveria mandar o JSON Schema em format")
	}
}

func TestAnswerTruncates(t *testing.T) {
	long := strings.Repeat("é", 3000)
	a := New(&fakeLLM{reply: `{"resposta":"` + long + `"}`}, "")
	got, err := a.Answer(context.Background(), Request{Question: Turn{Content: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got.Reply); n > MaxMessageLen {
		t.Errorf("tamanho = %d", n)
	}
}

func TestAnswerEmpty(t *testing.T) {
	a := New(&fakeLLM{reply: `{"resposta":""}`}, "")
	if _, err := a.Answer(context.Background(), Request{Question: Turn{Content: "x"}}); err == nil {
		t.Error("esperava erro para resposta vazia")
	}
}
