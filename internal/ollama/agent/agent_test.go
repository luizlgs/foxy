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
	f := &fakeLLM{reply: "beleza"}
	a := New(f, "persona", 1)

	got, err := a.Answer(context.Background(),
		[]Turn{
			{Author: "joao", Content: "que horas é o jogo?"},
			{FromBot: true, Content: "21h"},
		},
		Turn{Author: "maria", Content: "valeu"},
		nil,
	)
	if err != nil || got.Reply != "beleza" || got.Action != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
	if f.format != nil {
		t.Errorf("sem catálogo não deveria mandar format: %v", f.format)
	}

	want := []client.Message{
		{Role: client.RoleSystem, Content: "persona"},
		{Role: client.RoleUser, Content: "joao: que horas é o jogo?"},
		{Role: client.RoleAssistant, Content: "21h"},
		{Role: client.RoleUser, Content: "maria: valeu"},
	}
	if len(f.got) != len(want) {
		t.Fatalf("mensagens = %+v", f.got)
	}
	for i := range want {
		if f.got[i] != want[i] {
			t.Errorf("msg %d = %+v, want %+v", i, f.got[i], want[i])
		}
	}
}

func TestAnswerTruncates(t *testing.T) {
	a := New(&fakeLLM{reply: strings.Repeat("é", 3000)}, "", 1)
	got, err := a.Answer(context.Background(), nil, Turn{Content: "x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got.Reply); n > MaxMessageLen {
		t.Errorf("tamanho = %d", n)
	}
}

func TestAnswerEmpty(t *testing.T) {
	a := New(&fakeLLM{reply: ""}, "", 1)
	if _, err := a.Answer(context.Background(), nil, Turn{Content: "x"}, nil); err == nil {
		t.Error("esperava erro para resposta vazia")
	}
}
