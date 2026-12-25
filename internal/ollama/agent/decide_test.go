package agent

import (
	"context"
	"testing"

	"foxy/internal/ollama/client"
)

func TestShouldAnswer(t *testing.T) {
	for _, c := range []struct {
		reply         string
		want, wantErr bool
	}{
		{`{"responder":true}`, true, false},
		{`{"responder":false}`, false, false},
		{`{}`, false, true},
		{`não é json`, false, true},
	} {
		f := &fakeLLM{reply: c.reply}
		got, err := New(f, "persona").ShouldAnswer(context.Background(), "foxy, tudo bem?")
		if got != c.want || (err != nil) != c.wantErr {
			t.Errorf("%s: got %v, %v", c.reply, got, err)
		}
		if len(f.got) != 2 || f.got[1] != (client.Message{Role: client.RoleUser, Content: "foxy, tudo bem?"}) {
			t.Errorf("deveria mandar só as instruções e o texto: %+v", f.got)
		}
		if f.format == nil {
			t.Error("deveria mandar o JSON Schema em format")
		}
	}
}
