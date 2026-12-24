package music

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fakeYtDlp = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in
    -o) dir=$(dirname "$2"); shift ;;
    --) link="$2"; shift ;;
  esac
  shift
done
id="${link##*/}"
case "$id" in
  ruim) echo "indisponível" >&2; exit 1 ;;
  lenta) while [ ! -e "$(dirname "$0")/libera" ]; do sleep 0.01; done ;;
esac
echo audio > "$dir/$id.webm"
echo "Musica $id"
echo "$dir/$id.webm"
`

func newCommands(t *testing.T) (*Commands, *harness, string) {
	t.Helper()
	binDir := t.TempDir()
	bin := filepath.Join(binDir, "yt-dlp")
	if err := os.WriteFile(bin, []byte(fakeYtDlp), 0o755); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, time.Minute)
	return &Commands{Manager: h.m, Downloader: Downloader{Dir: t.TempDir(), Bin: bin}, Log: quietLog}, h, binDir
}

func TestAdicionaVariasNaOrdem(t *testing.T) {
	c, h, _ := newCommands(t)
	got := c.addAll(guild, channel, "Maria", []string{"https://youtu.be/a", "https://youtu.be/ruim", "https://youtu.be/b", "https://youtu.be/c"}, quietLog)
	want := "🎶 Tocando agora: **Musica a**\n😕 Não consegui baixar: <https://youtu.be/ruim>\n➕ Na fila (#1): **Musica b**\n➕ Na fila (#2): **Musica c**"
	if got != want {
		t.Errorf("resposta:\n%s\nesperava:\n%s", got, want)
	}
	h.waitStart(t)
	_, queue := h.m.Queue(guild)
	if len(queue) != 2 || queue[0].Title != "Musica b" || queue[1].Title != "Musica c" || queue[1].RequestedBy != "Maria" {
		t.Errorf("fila = %+v", queue)
	}
}

func TestUmaSoMantemAsMensagens(t *testing.T) {
	c, _, _ := newCommands(t)
	if got := c.addAll(guild, channel, "Maria", []string{"https://youtu.be/ruim"}, quietLog); !strings.HasPrefix(got, "Não consegui baixar essa música") {
		t.Errorf("download com erro: %q", got)
	}
	if got := c.addAll(guild, channel, "Maria", []string{"https://youtu.be/a"}, quietLog); got != "🎶 Tocando agora: **Musica a**" {
		t.Errorf("uma música: %q", got)
	}
}

func TestLimitePorPedido(t *testing.T) {
	c, h, _ := newCommands(t)
	links := make([]string, maxPerRequest+3)
	for i := range links {
		links[i] = "https://youtu.be/a"
	}
	got := c.addAll(guild, channel, "Maria", links, quietLog)
	if !strings.Contains(got, "ficaram 3 de fora") {
		t.Errorf("deveria avisar do limite: %q", got)
	}
	h.waitStart(t)
	if _, queue := h.m.Queue(guild); len(queue) != maxPerRequest-1 {
		t.Errorf("fila com %d, esperava %d", len(queue), maxPerRequest-1)
	}
}

func TestPararInterrompeOResto(t *testing.T) {
	c, h, binDir := newCommands(t)
	reply := make(chan string, 1)
	go func() {
		reply <- c.addAll(guild, channel, "Maria", []string{"https://youtu.be/a", "https://youtu.be/lenta", "https://youtu.be/b"}, quietLog)
	}()
	h.waitStart(t)
	if err := h.m.Stop(guild); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "libera"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := <-reply; !strings.Contains(got, "não adicionei o resto") {
		t.Errorf("resposta = %q", got)
	}
	if h.m.Active(guild) || h.connCount() != 1 {
		t.Errorf("não deveria voltar ao canal depois do para: ativo=%v conexões=%d", h.m.Active(guild), h.connCount())
	}
}
