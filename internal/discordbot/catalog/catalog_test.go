package catalog

import (
	"slices"
	"testing"

	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

func TestCatalogo(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range Actions() {
		if seen[a.Name] {
			t.Errorf("ação repetida: %s", a.Name)
		}
		seen[a.Name] = true
		if a.Description == "" {
			t.Errorf("%s sem descrição: a IA decide por ela", a.Name)
		}
		if act, ok := MusicAction(a.Name); !ok || act == music.ActionNone {
			t.Errorf("%s não está ligada a um comando de música", a.Name)
		}
	}
	if _, ok := MusicAction("banir_usuario"); ok {
		t.Error("ação fora do catálogo não deveria existir")
	}
}

func TestTrustedLink(t *testing.T) {
	msg := "maria: @Foxy coloca essa <https://music.youtube.com/watch?v=abc&list=RD> pra gente"
	cases := []struct {
		name, fromAI string
		texts        []string
		want         string
	}{
		{"link da mensagem", "https://music.youtube.com/watch?v=abc&list=RD", []string{msg}, "https://music.youtube.com/watch?v=abc&list=RD"},
		{"link com <> da IA", "<https://music.youtube.com/watch?v=abc&list=RD>", []string{msg}, "https://music.youtube.com/watch?v=abc&list=RD"},
		{"link do histórico", "https://youtu.be/xyz", []string{msg, "joao: ouve essa https://youtu.be/xyz!"}, "https://youtu.be/xyz"},
		{"link inventado pela IA", "https://youtu.be/inventado", []string{msg}, ""},
		{"link de outro site", "https://example.com/x", []string{"https://example.com/x"}, ""},
		{"IA sem link", "", []string{msg}, ""},
	}
	for _, c := range cases {
		if got := TrustedLink(c.fromAI, c.texts...); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLastLink(t *testing.T) {
	cases := []struct {
		name  string
		texts []string
		want  string
	}{
		{"o mais recente", []string{"https://youtu.be/antigo", "toca <https://youtu.be/novo>", "kkkk"}, "https://youtu.be/novo"},
		{"ignora outros sites", []string{"https://youtu.be/abc", "olha https://example.com/x"}, "https://youtu.be/abc"},
		{"sem link", []string{"oi", "tudo bem?"}, ""},
		{"vazio", nil, ""},
	}
	for _, c := range cases {
		if got := LastLink(c.texts...); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTrustedLinks(t *testing.T) {
	texts := []string{"https://youtu.be/a", "https://youtu.be/b"}
	got := TrustedLinks([]string{"https://youtu.be/b", "https://youtu.be/inventado", "https://youtu.be/a"}, texts...)
	if !slices.Equal(got, []string{"https://youtu.be/b", "https://youtu.be/a"}) {
		t.Errorf("got %v, esperava b e a, nessa ordem e sem o inventado", got)
	}
}

func TestRecentLinks(t *testing.T) {
	got := RecentLinks([]agent.Turn{
		{Author: "maria", Content: "toca https://youtu.be/a"},
		{Author: "joao", Content: "https://youtu.be/b e https://youtu.be/c"},
		{FromBot: true, Content: "Manda o link junto: `@Foxy toca https://music.youtube.com/watch?v=...`"},
		{Author: "ana", Content: "olha https://example.com/x"},
		{Author: "ana", Content: "https://youtu.be/a de novo"},
	})
	want := []agent.Link{
		{URL: "https://youtu.be/a", Author: "ana, maria"},
		{URL: "https://youtu.be/c", Author: "joao"},
		{URL: "https://youtu.be/b", Author: "joao"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
