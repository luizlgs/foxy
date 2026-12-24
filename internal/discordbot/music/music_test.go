package music

import (
	"slices"
	"strings"
	"testing"
)

func TestParseAction(t *testing.T) {
	cases := []struct {
		in   string
		cmd  Action
		arg  []string
		name string
	}{
		{"<@1001> toca https://music.youtube.com/watch?v=abc", ActionPlay, []string{"https://music.youtube.com/watch?v=abc"}, "toca com link"},
		{"<@!1001> Tocar <https://youtu.be/abc>", ActionPlay, []string{"https://youtu.be/abc"}, "maiúscula e link com <>"},
		{"<@1001> toca essa https://music.youtube.com/watch?v=abc", ActionPlay, []string{"https://music.youtube.com/watch?v=abc"}, "toca essa <link>"},
		{"<@1001> toca a música https://youtu.be/abc!", ActionPlay, []string{"https://youtu.be/abc"}, "link no meio com pontuação"},
		{"<@1001> toca https://youtu.be/abc e depois https://youtu.be/def", ActionPlay, []string{"https://youtu.be/abc", "https://youtu.be/def"}, "dois links: os dois, na ordem"},
		{"<@1001> toca algo animado", ActionNone, nil, "toca sem link vai para a IA"},
		{"<@1001> toca https://open.spotify.com/track/x", ActionPlay, []string{"https://open.spotify.com/track/x"}, "link de outro site (recusado depois)"},
		{"<@&50> play https://youtu.be/abc", ActionPlay, []string{"https://youtu.be/abc"}, "via cargo do bot"},
		{"toca https://youtu.be/abc <@1001>", ActionPlay, []string{"https://youtu.be/abc"}, "menção no fim"},
		{"<@1001> toca", ActionPlay, nil, "toca sem link"},
		{"<@1001> pula", ActionSkip, nil, "pula"},
		{"<@1001> próxima!", ActionSkip, nil, "próxima com pontuação"},
		{"<@1001> para", ActionStop, nil, "para"},
		{"<@1001> sai", ActionStop, nil, "sai"},
		{"<@1001> fila", ActionQueue, nil, "fila"},
		{"<@1001> para de falar", ActionNone, nil, "para em frase"},
		{"<@1001> pula essa parte e me explica", ActionNone, nil, "pula em frase"},
		{"<@1001> me recomenda um filme", ActionNone, nil, "conversa"},
		{"<@1001>", ActionNone, nil, "só a menção"},
		{"", ActionNone, nil, "vazio"},
	}
	for _, c := range cases {
		cmd, arg := ParseAction(c.in)
		if cmd != c.cmd || !slices.Equal(arg, c.arg) {
			t.Errorf("%s (%q): got (%v, %v), want (%v, %v)", c.name, c.in, cmd, arg, c.cmd, c.arg)
		}
	}
}

func TestFormatQueue(t *testing.T) {
	if got := formatQueue(nil, nil); !strings.Contains(got, "vazia") {
		t.Errorf("fila vazia: %q", got)
	}

	cur := &Track{Title: "Atual", RequestedBy: "Maria"}
	queue := make([]Track, 12)
	for i := range queue {
		queue[i] = Track{Title: "Musica", RequestedBy: "Joao"}
	}
	got := formatQueue(cur, queue)
	if !strings.HasPrefix(got, "🎶 Tocando: **Atual** (pedido por Maria)") {
		t.Errorf("deveria começar pela atual: %q", got)
	}
	if !strings.Contains(got, "10. **Musica**") || strings.Contains(got, "11.") {
		t.Errorf("deveria mostrar só 10 da fila: %q", got)
	}
	if !strings.Contains(got, "… e mais 2") {
		t.Errorf("deveria dizer quantas faltam: %q", got)
	}
}

func TestFindURLs(t *testing.T) {
	got := FindURLs("ouve <https://youtu.be/a> e https://music.youtube.com/watch?v=b&list=c. valeu (https://youtu.be/d)")
	want := []string{"https://youtu.be/a", "https://music.youtube.com/watch?v=b&list=c", "https://youtu.be/d"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := FindURLs("sem link"); len(got) != 0 {
		t.Errorf("sem link: %q", got)
	}
}
