package catalog

import (
	"testing"

	"foxy/internal/discordbot/music"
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
