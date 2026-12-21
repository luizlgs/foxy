package discordbot

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	dbot "github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/discordbot/commands"
)

// fakeDiscord simula a API REST do Discord e guarda os corpos dos POSTs.
type fakeDiscord struct {
	mu    sync.Mutex
	posts []map[string]any
	// rejectReplies faz o servidor recusar respostas com message_reference,
	// como o Discord faz quando a mensagem original foi apagada.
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
		// Do mais novo ao mais antigo, como a API real. A do meio vem sem
		// texto (sem a intent Message Content) e deve ser ignorada.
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
	b := &Bot{historySize: 10}

	turns := b.channelHistory(client, discord.Message{ID: 104, ChannelID: 10}, botID, quietLog)

	if !strings.Contains(f.lastQuery, "before=104") || !strings.Contains(f.lastQuery, "limit=10") {
		t.Errorf("query = %q, esperava before=104 e limit=10", f.lastQuery)
	}
	if len(turns) != 2 {
		t.Fatalf("turns = %+v, esperava 2 (a vazia é ignorada)", turns)
	}
	// Do mais antigo ao mais novo.
	if turns[0].Author != "Maria" || turns[0].FromBot || turns[0].Content != "@Foxy filme de terror?" {
		t.Errorf("turns[0] = %+v", turns[0])
	}
	if !turns[1].FromBot || turns[1].Content != "Assiste Hereditário!" {
		t.Errorf("turns[1] = %+v", turns[1])
	}
}

func TestChannelHistoryDisabled(t *testing.T) {
	f := &fakeDiscord{}
	b := &Bot{historySize: 0}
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

func TestRegisterCommandsEnviaListaVazia(t *testing.T) {
	cases := []struct {
		name    string
		guildID snowflake.ID
		path    string
	}{
		{"globais", 0, "/applications/5/commands"},
		{"no servidor", 77, "/applications/5/guilds/77/commands"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotPath, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				gotPath, gotBody = r.Method+" "+r.URL.Path, strings.TrimSpace(string(data))
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, "[]")
			}))
			defer srv.Close()

			b := &Bot{
				client: &dbot.Client{
					ApplicationID: 5,
					Rest:          rest.New(rest.NewClient("token-de-teste", rest.WithURL(srv.URL))),
				},
				guildID:  c.guildID,
				commands: map[string]commands.Command{},
				log:      quietLog,
			}
			if err := b.registerCommands(); err != nil {
				t.Fatal(err)
			}
			if gotPath != "PUT "+c.path {
				t.Errorf("chamada = %q, esperava PUT %s", gotPath, c.path)
			}
			// [] apaga os comandos antigos; null seria rejeitado/ignorado.
			if gotBody != "[]" {
				t.Errorf("corpo = %q, esperava []", gotBody)
			}
		})
	}
}
