package music

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/snowflake/v2"
)

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeConn registra o que o player faz com a conexão de voz.
type fakeConn struct {
	mu        sync.Mutex
	openedIn  snowflake.ID
	closed    bool
	providers []voice.OpusFrameProvider
	openErr   error
	// dead simula a disgo descartando a conexão (bot desconectado por fora).
	dead bool
}

func (c *fakeConn) kill() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dead = true
}

func (c *fakeConn) isAlive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.dead
}

func (c *fakeConn) Open(_ context.Context, channelID snowflake.ID, _, _ bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.openedIn = channelID
	return c.openErr
}

func (c *fakeConn) Close(context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}

func (c *fakeConn) SetOpusFrameProvider(p voice.OpusFrameProvider) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.providers = append(c.providers, p)
}

func (c *fakeConn) channel() snowflake.ID {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.openedIn
}

func (c *fakeConn) providerCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.providers)
}

func (c *fakeConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// fakeStream é uma música que só acaba quando o teste manda (finish) ou
// quando é pulada (Close).
type fakeStream struct {
	path string
	once sync.Once
	done chan struct{}
}

func (s *fakeStream) ProvideOpusFrame() ([]byte, error) { return nil, io.EOF }
func (s *fakeStream) Close()                            { s.finish() }
func (s *fakeStream) Done() <-chan struct{}             { return s.done }
func (s *fakeStream) Err() error                        { return nil }
func (s *fakeStream) finish()                           { s.once.Do(func() { close(s.done) }) }

// harness monta um Manager com conexões e streams falsos.
type harness struct {
	m       *Manager
	mu      sync.Mutex
	conns   []*fakeConn
	openErr error
	started chan *fakeStream // cada música que começa a tocar
}

func newHarness(t *testing.T, idle time.Duration) *harness {
	t.Helper()
	h := &harness{started: make(chan *fakeStream, 10)}
	h.m = NewManager(
		func(snowflake.ID) VoiceConn {
			h.mu.Lock()
			defer h.mu.Unlock()
			c := &fakeConn{openErr: h.openErr}
			h.conns = append(h.conns, c)
			return c
		},
		func(_ snowflake.ID, c VoiceConn) bool { return c.(*fakeConn).isAlive() },
		func(path string) (Stream, error) {
			s := &fakeStream{path: path, done: make(chan struct{})}
			h.started <- s
			return s, nil
		},
		idle, quietLog,
	)
	t.Cleanup(h.m.Close)
	return h
}

func (h *harness) conn(i int) *fakeConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[i]
}

func (h *harness) connCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// track cria uma música com um arquivo de verdade, para conferir a limpeza.
func track(t *testing.T, title string) Track {
	t.Helper()
	path := filepath.Join(t.TempDir(), title+".webm")
	if err := os.WriteFile(path, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Track{Title: title, Path: path}
}

func (h *harness) waitStart(t *testing.T) *fakeStream {
	t.Helper()
	select {
	case s := <-h.started:
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("nenhuma música começou a tocar")
		return nil
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("esperando: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

const guild, channel snowflake.ID = 1, 2

func TestFilaTocaEmOrdem(t *testing.T) {
	h := newHarness(t, time.Minute)
	a, b := track(t, "a"), track(t, "b")

	if pos, err := h.m.Enqueue(guild, channel, a); err != nil || pos != 0 {
		t.Fatalf("primeira: pos=%d err=%v, esperava tocar já (0)", pos, err)
	}
	first := h.waitStart(t)
	if first.path != a.Path {
		t.Fatalf("tocando %s, esperava a", first.path)
	}
	if got := h.conn(0).channel(); got != channel {
		t.Errorf("entrou no canal %d, esperava %d", got, channel)
	}

	if pos, err := h.m.Enqueue(guild, channel, b); err != nil || pos != 1 {
		t.Fatalf("segunda: pos=%d err=%v, esperava 1", pos, err)
	}
	cur, queue := h.m.Queue(guild)
	if cur == nil || cur.Title != "a" || len(queue) != 1 || queue[0].Title != "b" {
		t.Errorf("fila = %v %v", cur, queue)
	}

	first.finish() // a música acaba sozinha
	second := h.waitStart(t)
	if second.path != b.Path {
		t.Fatalf("tocando %s, esperava b", second.path)
	}
	waitFor(t, "apagar o arquivo da música que acabou", func() bool { return !fileExists(a.Path) })

	if h.connCount() != 1 {
		t.Errorf("abriu %d conexões, esperava 1", h.connCount())
	}
	if n := h.conn(0).providerCount(); n != 2 {
		t.Errorf("SetOpusFrameProvider chamado %d vezes, esperava 2", n)
	}
}

func TestPular(t *testing.T) {
	h := newHarness(t, time.Minute)
	if _, err := h.m.Skip(guild); !errors.Is(err, ErrNotPlaying) {
		t.Errorf("pular sem nada tocando: %v", err)
	}

	h.m.Enqueue(guild, channel, track(t, "a"))
	h.waitStart(t)
	h.m.Enqueue(guild, channel, track(t, "b"))

	skipped, err := h.m.Skip(guild)
	if err != nil || skipped.Title != "a" {
		t.Fatalf("pulou %q, %v", skipped.Title, err)
	}
	if next := h.waitStart(t); filepath.Base(next.path) != "b.webm" {
		t.Errorf("depois de pular, tocando %s", next.path)
	}
}

func TestParar(t *testing.T) {
	h := newHarness(t, time.Minute)
	a, b := track(t, "a"), track(t, "b")
	h.m.Enqueue(guild, channel, a)
	h.waitStart(t)
	h.m.Enqueue(guild, channel, b)

	if err := h.m.Stop(guild); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "sair do canal", h.conn(0).isClosed)
	waitFor(t, "remover o player", func() bool { c, _ := h.m.Queue(guild); return c == nil })
	waitFor(t, "apagar os arquivos", func() bool { return !fileExists(a.Path) && !fileExists(b.Path) })

	if err := h.m.Stop(guild); !errors.Is(err, ErrNotPlaying) {
		t.Errorf("parar de novo: %v", err)
	}
}

func TestSaiQuandoAFilaFicaVazia(t *testing.T) {
	h := newHarness(t, 50*time.Millisecond)
	h.m.Enqueue(guild, channel, track(t, "a"))
	h.waitStart(t).finish()

	waitFor(t, "sair do canal depois do tempo de espera", h.conn(0).isClosed)

	// Um pedido novo depois disso entra de novo no canal.
	if pos, err := h.m.Enqueue(guild, channel, track(t, "b")); err != nil || pos != 0 {
		t.Fatalf("depois de sair: pos=%d err=%v", pos, err)
	}
	h.waitStart(t)
	if h.connCount() != 2 {
		t.Errorf("conexões = %d, esperava uma nova", h.connCount())
	}
}

func TestErroAoEntrarNoCanal(t *testing.T) {
	h := newHarness(t, time.Minute)
	h.openErr = errors.New("sem permissão")

	if _, err := h.m.Enqueue(guild, channel, track(t, "a")); err == nil {
		t.Fatal("esperava erro ao entrar no canal")
	}
	if !h.conn(0).isClosed() {
		t.Error("a conexão que falhou deveria ser fechada")
	}
	if c, q := h.m.Queue(guild); c != nil || q != nil {
		t.Error("não deveria sobrar player")
	}
}

// Reproduz o bug: desconectaram o bot do canal e pediram outra música. O
// bot respondia "tocando" mas não entrava de novo no canal.
func TestEntraDeNovoDepoisDeDesconectado(t *testing.T) {
	h := newHarness(t, time.Minute)
	a := track(t, "a")
	h.m.Enqueue(guild, channel, a)
	first := h.waitStart(t)

	// Alguém desconecta o bot: a disgo descarta a conexão e fecha o áudio.
	h.conn(0).kill()
	first.Close()

	b := track(t, "b")
	pos, err := h.m.Enqueue(guild, channel, b)
	if err != nil || pos != 0 {
		t.Fatalf("pedido depois de desconectado: pos=%d err=%v, esperava tocar já", pos, err)
	}
	if next := h.waitStart(t); next.path != b.Path {
		t.Fatalf("tocando %s, esperava b", next.path)
	}
	if h.connCount() != 2 {
		t.Fatalf("conexões = %d, esperava uma nova", h.connCount())
	}
	if h.conn(1).channel() != channel {
		t.Error("a nova conexão deveria entrar no canal")
	}
	if h.conn(0).isClosed() {
		t.Error("a conexão morta já foi fechada pela disgo; o player não deveria fechar de novo")
	}
}

func TestCheckConnection(t *testing.T) {
	h := newHarness(t, time.Minute)
	a, b := track(t, "a"), track(t, "b")
	h.m.Enqueue(guild, channel, a)
	playing := h.waitStart(t)
	h.m.Enqueue(guild, channel, b)

	// Com a conexão viva, nada muda (ex.: aviso atrasado de uma conexão antiga).
	h.m.CheckConnection(guild)
	if cur, q := h.m.Queue(guild); cur == nil || len(q) != 1 {
		t.Fatalf("conexão viva não deveria ser afetada: %v %v", cur, q)
	}

	select {
	case <-playing.Done():
		t.Fatal("com a conexão viva, a música não deveria ser interrompida")
	default:
	}

	// Removeram o bot da call.
	h.conn(0).kill()
	h.m.CheckConnection(guild)

	select {
	case <-playing.Done(): // o stream da música atual foi fechado
	case <-time.After(2 * time.Second):
		t.Fatal("o stream da música atual deveria ser fechado")
	}
	waitFor(t, "descartar o player", func() bool { c, _ := h.m.Queue(guild); return c == nil })
	waitFor(t, "apagar os arquivos", func() bool { return !fileExists(a.Path) && !fileExists(b.Path) })
	if h.conn(0).isClosed() {
		t.Error("não deveria fechar de novo uma conexão que a disgo já fechou")
	}
	select {
	case s := <-h.started:
		t.Fatalf("nada deveria tocar sozinho depois de removido (tocou %s)", s.path)
	case <-time.After(100 * time.Millisecond):
	}

	h.m.CheckConnection(guild) // sem player: não faz nada

	// Só a próxima menção inicia de novo, entrando no canal.
	if pos, err := h.m.Enqueue(guild, channel, track(t, "c")); err != nil || pos != 0 {
		t.Fatalf("próximo pedido: pos=%d err=%v", pos, err)
	}
	h.waitStart(t)
	if h.connCount() != 2 {
		t.Errorf("conexões = %d, esperava uma nova", h.connCount())
	}
}
