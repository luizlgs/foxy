package mentions

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"foxy/internal/discordbot/history"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
)

type fakeDiscord struct {
	mu            sync.Mutex
	posts         []map[string]any
	rejectReplies bool
	lastQuery     string
}

func (f *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/channels/10/messages":
		f.mu.Lock()
		f.lastQuery = r.URL.RawQuery
		f.mu.Unlock()
		io.WriteString(w, `[
			{"id":"103","channel_id":"10","content":"Assiste Hereditário!","author":{"id":"1001","username":"foxy","bot":true}},
			{"id":"102","channel_id":"10","content":"","author":{"id":"3","username":"joao"}},
			{"id":"101","channel_id":"10","content":"<@1001> filme de terror?","author":{"id":"2002","username":"maria123","global_name":"Maria"},
			 "mentions":[{"id":"1001","username":"foxy","global_name":"Foxy","bot":true}]}
		]`)

	case r.Method == http.MethodPost && r.URL.Path == "/channels/10/messages":
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.posts = append(f.posts, body)
		reject := f.rejectReplies
		f.mu.Unlock()

		if _, isReply := body["message_reference"]; isReply && reject {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"code":50035,"message":"Invalid Form Body"}`)
			return
		}
		io.WriteString(w, `{"id":"200","channel_id":"10","content":"ok","author":{"id":"1001","username":"foxy","bot":true}}`)

	default:
		http.NotFound(w, r)
	}
}

func newFakeRest(t *testing.T, f *fakeDiscord) rest.Rest {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return rest.New(rest.NewClient("token-de-teste", rest.WithURL(srv.URL)))
}

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestChannelHistory(t *testing.T) {
	f := &fakeDiscord{}
	client := newFakeRest(t, f)
	b := &Handler{history: history.New(8)}

	turns := b.channelHistory(client, discord.Message{ID: 104, ChannelID: 10}, botID, quietLog)

	if !strings.Contains(f.lastQuery, "before=104") || !strings.Contains(f.lastQuery, "limit=16") {
		t.Errorf("query = %q, esperava before=104 e limit=16", f.lastQuery)
	}
	if len(turns) != 2 {
		t.Fatalf("turns = %+v, esperava 2 (a vazia é ignorada)", turns)
	}
	if turns[0].Author != "Maria" || turns[0].FromBot || turns[0].Content != "@Foxy filme de terror?" {
		t.Errorf("turns[0] = %+v", turns[0])
	}
	if !turns[1].FromBot || turns[1].Content != "Assiste Hereditário!" {
		t.Errorf("turns[1] = %+v", turns[1])
	}
}

func TestChannelHistoryDisabled(t *testing.T) {
	f := &fakeDiscord{}
	b := &Handler{history: history.New(0)}
	if turns := b.channelHistory(newFakeRest(t, f), discord.Message{ID: 1, ChannelID: 10}, botID, quietLog); turns != nil {
		t.Errorf("com historySize 0 não deveria buscar histórico: %+v", turns)
	}
	if f.lastQuery != "" {
		t.Error("não deveria ter chamado a API")
	}
}

func TestSendReply(t *testing.T) {
	f := &fakeDiscord{}
	client := newFakeRest(t, f)

	if err := sendReply(client, discord.Message{ID: 101, ChannelID: 10}, "oi @everyone", quietLog); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 1 {
		t.Fatalf("posts = %d, esperava 1", len(f.posts))
	}
	body := f.posts[0]

	if body["content"] != "oi @everyone" {
		t.Errorf("content = %v", body["content"])
	}
	ref, _ := body["message_reference"].(map[string]any)
	if ref["message_id"] != "101" {
		t.Errorf("message_reference = %v", body["message_reference"])
	}
	am, _ := body["allowed_mentions"].(map[string]any)
	if parse, ok := am["parse"].([]any); !ok || len(parse) != 0 {
		t.Errorf("allowed_mentions.parse = %v, esperava [] (ninguém notificado)", am["parse"])
	}
	if am["replied_user"] != true {
		t.Errorf("allowed_mentions.replied_user = %v, esperava true", am["replied_user"])
	}
}

func TestSendReplyOriginalApagada(t *testing.T) {
	f := &fakeDiscord{rejectReplies: true}
	client := newFakeRest(t, f)

	if err := sendReply(client, discord.Message{ID: 101, ChannelID: 10}, "oi", quietLog); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 2 {
		t.Fatalf("posts = %d, esperava 2 (resposta recusada + envio normal)", len(f.posts))
	}
	if _, isReply := f.posts[1]["message_reference"]; isReply {
		t.Error("a segunda tentativa não deveria referenciar a mensagem apagada")
	}
}

func TestChannelHistoryRemoveEmBlocos(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		before, _ := strconv.Atoi(r.URL.Query().Get("before"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit < 1 || limit > 100 {
			http.Error(w, "limite inválido", http.StatusBadRequest)
			return
		}
		msgs := []map[string]any{}
		for id := before - 1; id > 0 && len(msgs) < limit; id-- {
			msgs = append(msgs, map[string]any{
				"id": strconv.Itoa(id), "channel_id": "10", "content": "msg " + strconv.Itoa(id),
				"author": map[string]any{"id": "3", "username": "joao"},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(msgs)
	}))
	defer srv.Close()
	client := rest.New(rest.NewClient("token-de-teste", rest.WithURL(srv.URL)))
	b := &Handler{history: history.New(100)}

	for _, c := range []struct {
		id, wantLen, wantRequests int
		wantFirst                 string
	}{
		{1001, 100, 1, "msg 901"},
		{1002, 101, 2, "msg 901"},
		{1010, 109, 2, "msg 901"},
		{1020, 119, 2, "msg 901"},
		{1021, 100, 2, "msg 921"},
		{1022, 101, 2, "msg 921"},
	} {
		requests = 0
		turns := b.channelHistory(client, discord.Message{ID: snowflake.ID(c.id), ChannelID: 10}, botID, quietLog)
		if len(turns) != c.wantLen || turns[0].Content != c.wantFirst || turns[len(turns)-1].Content != "msg "+strconv.Itoa(c.id-1) || requests != c.wantRequests {
			t.Errorf("mensagem %d: %d mensagens a partir de %q em %d consultas, esperava %d a partir de %q em %d",
				c.id, len(turns), turns[0].Content, requests, c.wantLen, c.wantFirst, c.wantRequests)
		}
	}
}
