package music

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/disgoorg/disgo/voice"
	"github.com/disgoorg/snowflake/v2"
)

// VoiceConn é o que o player usa da conexão de voz da disgo (voice.Conn).
type VoiceConn interface {
	Open(ctx context.Context, channelID snowflake.ID, selfMute bool, selfDeaf bool) error
	Close(ctx context.Context)
	SetOpusFrameProvider(provider voice.OpusFrameProvider)
}

// ConnFunc cria a conexão de voz de um servidor.
type ConnFunc func(guildID snowflake.ID) VoiceConn

// AliveFunc diz se conn ainda é a conexão de voz ativa do servidor. A disgo
// descarta a conexão quando o bot sai do canal por fora (alguém o
// desconectou, o canal foi apagado...): aí o player precisa de uma nova.
type AliveFunc func(guildID snowflake.ID, conn VoiceConn) bool

const (
	// openTimeout é quanto esperamos para entrar no canal de voz.
	openTimeout = 30 * time.Second
	// DefaultIdleTimeout é quanto o bot espera no canal depois que a fila acaba.
	DefaultIdleTimeout = 2 * time.Minute
)

// ErrNotPlaying indica que não há nada tocando no servidor.
var ErrNotPlaying = errors.New("nada tocando")

// Manager controla um player (fila + conexão de voz) por servidor.
type Manager struct {
	conns       ConnFunc
	alive       AliveFunc
	streams     StreamFunc
	idleTimeout time.Duration
	log         *slog.Logger

	mu      sync.Mutex
	players map[snowflake.ID]*guildPlayer
}

// NewManager cria o gerenciador. alive diz se uma conexão ainda vale (nil =
// sempre); idleTimeout é quanto o bot fica no canal depois que a fila acaba
// (0 = DefaultIdleTimeout).
func NewManager(conns ConnFunc, alive AliveFunc, streams StreamFunc, idleTimeout time.Duration, log *slog.Logger) *Manager {
	if idleTimeout <= 0 {
		idleTimeout = DefaultIdleTimeout
	}
	if alive == nil {
		alive = func(snowflake.ID, VoiceConn) bool { return true }
	}
	return &Manager{
		conns:       conns,
		alive:       alive,
		streams:     streams,
		idleTimeout: idleTimeout,
		log:         log,
		players:     make(map[snowflake.ID]*guildPlayer),
	}
}

// Enqueue coloca a música na fila do servidor, entrando no canal de voz se
// o bot ainda não estiver nele. Devolve a posição na fila: 0 = vai tocar
// agora. Se o bot já estiver em outro canal do servidor, continua lá.
func (m *Manager) Enqueue(guildID, channelID snowflake.ID, t Track) (int, error) {
	// O player pode encerrar entre a busca e o enqueue (fila vazia há muito
	// tempo, ou alguém pediu para parar): nesse caso, tenta com um novo.
	for attempt := 0; attempt < 3; attempt++ {
		p, err := m.player(guildID, channelID)
		if err != nil {
			return 0, err
		}
		if pos, ok := p.enqueue(t); ok {
			return pos, nil
		}
		<-p.exited
	}
	return 0, errors.New("o player foi encerrado, tente de novo")
}

// Skip pula a música atual. Devolve a música pulada.
func (m *Manager) Skip(guildID snowflake.ID) (Track, error) {
	p := m.get(guildID)
	if p == nil {
		return Track{}, ErrNotPlaying
	}
	return p.skip()
}

// Stop limpa a fila, para a música e sai do canal de voz.
func (m *Manager) Stop(guildID snowflake.ID) error {
	p := m.get(guildID)
	if p == nil {
		return ErrNotPlaying
	}
	p.stop()
	return nil
}

// Queue devolve a música atual (nil se nenhuma) e as próximas da fila.
func (m *Manager) Queue(guildID snowflake.ID) (*Track, []Track) {
	p := m.get(guildID)
	if p == nil {
		return nil, nil
	}
	return p.snapshot()
}

// CheckConnection encerra o player do servidor se a conexão de voz dele
// morreu (o bot foi desconectado do canal por alguém). Chame quando o bot
// sair de um canal de voz. Não afeta um player com conexão válida, então um
// aviso atrasado de uma conexão antiga não derruba a atual.
func (m *Manager) CheckConnection(guildID snowflake.ID) {
	p := m.get(guildID)
	if p == nil || m.alive(guildID, p.conn) {
		return
	}
	if p.lose() {
		p.log.Info("bot foi desconectado do canal de voz; fila descartada")
	}
}

// Close para todos os players (ao desligar o bot).
func (m *Manager) Close() {
	m.mu.Lock()
	players := make([]*guildPlayer, 0, len(m.players))
	for _, p := range m.players {
		players = append(players, p)
	}
	m.mu.Unlock()
	for _, p := range players {
		p.stop()
	}
	for _, p := range players {
		<-p.exited
	}
}

func (m *Manager) get(guildID snowflake.ID) *guildPlayer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.players[guildID]
}

// player devolve o player do servidor, criando-o (e entrando no canal) se
// necessário. O lock fica preso durante a conexão para dois pedidos
// simultâneos não abrirem duas conexões.
func (m *Manager) player(guildID, channelID snowflake.ID) (*guildPlayer, error) {
	m.mu.Lock()
	for {
		p, ok := m.players[guildID]
		if !ok {
			break
		}
		if !p.isStopping() {
			if m.alive(guildID, p.conn) {
				m.mu.Unlock()
				return p, nil
			}
			// A conexão morreu (desconectaram o bot): descarta o player.
			if p.lose() {
				p.log.Info("conexão de voz perdida; entrando de novo no canal")
			}
		}
		// Está saindo do canal: espera terminar para criar um novo.
		m.mu.Unlock()
		<-p.exited
		m.mu.Lock()
	}
	defer m.mu.Unlock()

	conn := m.conns(guildID)
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	// selfDeaf: o bot não precisa ouvir ninguém.
	if err := conn.Open(ctx, channelID, false, true); err != nil {
		closeConn(conn)
		return nil, fmt.Errorf("entrando no canal de voz: %w", err)
	}

	p := &guildPlayer{
		guildID: guildID,
		conn:    conn,
		streams: m.streams,
		idle:    m.idleTimeout,
		log:     m.log.With("servidor", guildID),
		wake:    make(chan struct{}, 1),
		exited:  make(chan struct{}),
	}
	m.players[guildID] = p
	go func() {
		p.run()
		m.mu.Lock()
		if m.players[guildID] == p {
			delete(m.players, guildID)
		}
		m.mu.Unlock()
		close(p.exited)
	}()
	return p, nil
}

func closeConn(c VoiceConn) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.Close(ctx)
}

// guildPlayer toca a fila de um servidor numa goroutine própria (run).
type guildPlayer struct {
	guildID snowflake.ID
	conn    VoiceConn
	streams StreamFunc
	idle    time.Duration
	log     *slog.Logger

	mu       sync.Mutex
	queue    []Track
	current  *Track
	stream   Stream
	stopping bool
	// connLost indica que a conexão já foi fechada por fora: não precisa
	// (nem deve) fechar de novo ao encerrar.
	connLost bool

	wake   chan struct{} // avisa run que chegou música ou pediram para parar
	exited chan struct{} // fecha quando run termina
}

// enqueue devolve false se o player já está encerrando.
func (p *guildPlayer) enqueue(t Track) (int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopping {
		return 0, false
	}
	p.queue = append(p.queue, t)
	pos := len(p.queue)
	if p.current == nil {
		pos-- // nada tocando: a primeira da fila toca já
	}
	p.signal()
	return pos, true
}

func (p *guildPlayer) isStopping() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopping
}

func (p *guildPlayer) skip() (Track, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.current == nil || p.stream == nil {
		return Track{}, ErrNotPlaying
	}
	skipped := *p.current
	p.stream.Close() // run percebe pelo Done e vai para a próxima
	return skipped, nil
}

func (p *guildPlayer) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopLocked()
}

// lose encerra o player porque a conexão morreu. Devolve false se ele já
// estava encerrando.
func (p *guildPlayer) lose() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopping {
		return false
	}
	p.connLost = true
	p.stopLocked()
	return true
}

func (p *guildPlayer) stopLocked() {
	p.stopping = true
	for _, t := range p.queue {
		t.Cleanup()
	}
	p.queue = nil
	if p.stream != nil {
		p.stream.Close()
	}
	p.signal()
}

func (p *guildPlayer) snapshot() (*Track, []Track) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var cur *Track
	if p.current != nil {
		c := *p.current
		cur = &c
	}
	return cur, append([]Track(nil), p.queue...)
}

// signal acorda run sem bloquear (wake tem buffer 1).
func (p *guildPlayer) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// run toca as músicas da fila até pararem o player ou a fila ficar vazia
// por mais que o tempo de espera. Depois sai do canal de voz.
func (p *guildPlayer) run() {
	defer func() {
		p.mu.Lock()
		lost := p.connLost
		p.mu.Unlock()
		if !lost {
			closeConn(p.conn)
		}
	}()
	for {
		t, ok := p.next()
		if !ok {
			return
		}
		p.play(t)
	}
}

// next espera a próxima música. Devolve false se pediram para parar ou se a
// fila ficou vazia por mais que p.idle.
func (p *guildPlayer) next() (Track, bool) {
	timer := time.NewTimer(p.idle)
	defer timer.Stop()
	for {
		p.mu.Lock()
		if p.stopping {
			p.mu.Unlock()
			return Track{}, false
		}
		if len(p.queue) > 0 {
			t := p.queue[0]
			p.queue = p.queue[1:]
			p.mu.Unlock()
			return t, true
		}
		p.mu.Unlock()

		select {
		case <-p.wake:
		case <-timer.C:
			p.log.Info("fila vazia, saindo do canal de voz")
			p.mu.Lock()
			p.stopping = true
			p.mu.Unlock()
			return Track{}, false
		}
	}
}

func (p *guildPlayer) play(t Track) {
	defer t.Cleanup()

	stream, err := p.streams(t.Path)
	if err != nil {
		p.log.Error("erro ao abrir a música", "musica", t.Title, "erro", err)
		return
	}

	p.mu.Lock()
	if p.stopping { // pararam enquanto o ffmpeg abria
		p.mu.Unlock()
		stream.Close()
		return
	}
	p.current, p.stream = &t, stream
	p.mu.Unlock()

	p.log.Info("tocando", "musica", t.Title, "pedido_por", t.RequestedBy)
	p.conn.SetOpusFrameProvider(stream)
	<-stream.Done()
	if err := stream.Err(); err != nil {
		p.log.Error("erro durante a música", "musica", t.Title, "erro", err)
	}

	p.mu.Lock()
	p.current, p.stream = nil, nil
	p.mu.Unlock()
}
