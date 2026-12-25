package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("path = %s", r.URL.Path)
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Model != "gemma4:12b" || req.Stream || req.Think || len(req.Messages) != 2 || req.Format != nil {
			t.Errorf("requisição inesperada: %+v", req)
		}
		w.Write([]byte(`{"message":{"role":"assistant","content":"  Olá!  "}}`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/", "gemma4:12b", false)
	got, err := c.Chat(context.Background(), []Message{
		{Role: RoleSystem, Content: "sys"},
		{Role: RoleUser, Content: "oi"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Olá!" {
		t.Errorf("got %q", got)
	}
}

func TestChatError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"model 'x' not found"}`))
	}))
	defer srv.Close()

	_, err := New(srv.URL, "x", false).Chat(context.Background(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v", err)
	}
}

func TestChatEnviaFormat(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(`{"message":{"role":"assistant","content":"{\"ok\":true}"}}`))
	}))
	defer srv.Close()

	schema := map[string]any{"type": "object"}
	out, err := New(srv.URL, "m", false).Chat(context.Background(), nil, schema)
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"ok":true}` {
		t.Errorf("resposta = %q", out)
	}
	if f, ok := got["format"].(map[string]any); !ok || f["type"] != "object" {
		t.Errorf("format enviado = %v", got["format"])
	}
	if o, ok := got["options"].(map[string]any); !ok || o["num_predict"] != float64(maxTokens) {
		t.Errorf("options enviado = %v, esperava num_predict=%d", got["options"], maxTokens)
	}
}

func TestPreload(t *testing.T) {
	var req chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		w.Write([]byte(`{"message":{"role":"assistant","content":"O"}}`))
	}))
	defer srv.Close()

	if err := New(srv.URL, "x", false).Preload(context.Background(), []Message{{Role: RoleSystem, Content: "sys"}}); err != nil {
		t.Fatal(err)
	}
	if req.Options == nil || req.Options.NumPredict != 1 || len(req.Messages) != 1 {
		t.Errorf("deveria só ler o prompt, gerando 1 token: %+v", req)
	}
}
