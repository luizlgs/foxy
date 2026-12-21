package ollamaagent

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"foxy/internal/ollamaclient"
)

type fakeLLM struct {
	got   []ollamaclient.Message
	reply string
}

func (f *fakeLLM) Chat(_ context.Context, msgs []ollamaclient.Message) (string, error) {
	f.got = msgs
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
	)
	if err != nil || got != "beleza" {
		t.Fatalf("got %q, %v", got, err)
	}

	want := []ollamaclient.Message{
		{Role: ollamaclient.RoleSystem, Content: "persona"},
		{Role: ollamaclient.RoleUser, Content: "joao: que horas é o jogo?"},
		{Role: ollamaclient.RoleAssistant, Content: "21h"},
		{Role: ollamaclient.RoleUser, Content: "maria: valeu"},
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
	got, err := a.Answer(context.Background(), nil, Turn{Content: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got); n > MaxMessageLen {
		t.Errorf("tamanho = %d", n)
	}
}

func TestAnswerEmpty(t *testing.T) {
	a := New(&fakeLLM{reply: ""}, "", 1)
	if _, err := a.Answer(context.Background(), nil, Turn{Content: "x"}); err == nil {
		t.Error("esperava erro para resposta vazia")
	}
}
