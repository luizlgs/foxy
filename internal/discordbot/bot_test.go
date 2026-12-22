package discordbot

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dbot "github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/discordbot/commands"
)

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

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
