package agent

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestWarmUpMandaAParteFixa(t *testing.T) {
	f := &fakeLLM{reply: `{"resposta":"oi","acao":null,"parametros":null}`}
	a := New(f, "persona")
	if err := a.WarmUp(context.Background(), testCatalog); err != nil {
		t.Fatal(err)
	}
	if len(f.preloaded) != 4 {
		t.Fatalf("aquecimentos = %d, esperava 4", len(f.preloaded))
	}

	if _, err := a.Answer(context.Background(), Request{
		History:  []Turn{{Author: "joao", Content: "e aí"}},
		Question: Turn{Author: "maria", Content: "oi"},
		Catalog:  testCatalog,
	}); err != nil {
		t.Fatal(err)
	}
	fixed := f.got[:2]
	first, second := f.preloaded[0], f.preloaded[1]
	if !slices.Equal(first[:2], fixed) || !slices.Equal(second[:2], fixed) {
		t.Error("o aquecimento deveria começar igual a uma resposta de verdade")
	}
	if first[2].Role == second[2].Role {
		t.Error("os dois aquecimentos deveriam divergir logo depois das instruções, para o Ollama guardar esse ponto")
	}

	f.reply = `{"responder":true}`
	if _, err := a.ShouldAnswer(context.Background(), nil, Turn{Author: "ana", Content: "foxy?"}); err != nil {
		t.Fatal(err)
	}
	if f.preloaded[2][0] != f.got[0] || f.preloaded[3][0] != f.got[0] || f.preloaded[2][1] == f.preloaded[3][1] {
		t.Error("deveria aquecer também as instruções da decisão, com continuações diferentes")
	}
}

func TestWarmUpErro(t *testing.T) {
	f := &fakeLLM{preloadErr: errors.New("fora do ar")}
	if err := New(f, "persona").WarmUp(context.Background(), testCatalog); err == nil || len(f.preloaded) != 1 {
		t.Errorf("deveria parar no primeiro erro: %v, %d tentativas", err, len(f.preloaded))
	}
}
