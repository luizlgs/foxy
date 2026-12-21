package ollamaclient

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
		if req.Model != "gemma4:12b" || req.Stream || req.Think || len(req.Messages) != 2 {
			t.Errorf("requisição inesperada: %+v", req)
		}
		w.Write([]byte(`{"message":{"role":"assistant","content":"  Olá!  "}}`))
	}))
	defer srv.Close()

	c := New(srv.URL+"/", "gemma4:12b", false)
	got, err := c.Chat(context.Background(), []Message{
		{Role: RoleSystem, Content: "sys"},
		{Role: RoleUser, Content: "oi"},
	})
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

	_, err := New(srv.URL, "x", false).Chat(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v", err)
	}
}
