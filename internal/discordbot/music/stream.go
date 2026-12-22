package music

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
)

// Stream entrega quadros Opus de uma música para a conexão de voz.
// Implementa voice.OpusFrameProvider da disgo.
type Stream interface {
	// ProvideOpusFrame devolve o próximo quadro Opus (20 ms de áudio).
	// Devolve io.EOF quando a música acaba.
	ProvideOpusFrame() ([]byte, error)
	// Close interrompe a música (usado para pular/parar).
	Close()
	// Done fecha quando a música acabou ou foi interrompida.
	Done() <-chan struct{}
	// Err devolve o erro que encerrou o stream, ou nil se acabou normalmente.
	Err() error
}

// StreamFunc abre um Stream para o arquivo de áudio path.
type StreamFunc func(path string) (Stream, error)

// ffmpegStream converte um arquivo de áudio para Opus com o ffmpeg e lê os
// quadros do Ogg que ele gera.
type ffmpegStream struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	ogg    *oggReader
	stderr *bytes.Buffer

	once sync.Once
	done chan struct{}
	mu   sync.Mutex
	err  error

	// cmd.Wait só pode ser chamado uma vez, e só depois de ler todo o stdout.
	waitOnce sync.Once
	waitErr  error
}

// FFmpegStream é o StreamFunc de produção: usa o ffmpeg do PATH.
func FFmpegStream(path string) (Stream, error) {
	return newFFmpegStream("ffmpeg", path)
}

func newFFmpegStream(bin, path string) (*ffmpegStream, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin,
		"-hide_banner", "-loglevel", "error",
		"-i", path,
		"-vn", // ignora vídeo, se houver
		// O formato que o Discord espera: Opus, 48 kHz, estéreo, quadros de 20 ms.
		"-c:a", "libopus",
		"-b:a", "128k",
		"-ar", "48000",
		"-ac", "2",
		"-frame_duration", "20",
		"-application", "audio",
		"-f", "ogg",
		"pipe:1",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("iniciando ffmpeg: %w", err)
	}
	return &ffmpegStream{
		cmd:    cmd,
		cancel: cancel,
		ogg:    newOggReader(stdout),
		stderr: stderr,
		done:   make(chan struct{}),
	}, nil
}

func (s *ffmpegStream) ProvideOpusFrame() ([]byte, error) {
	select {
	case <-s.done:
		return nil, io.EOF
	default:
	}

	frame, err := s.ogg.NextPacket()
	if err != nil {
		if errors.Is(err, io.EOF) {
			s.finish(s.wait())
		} else {
			s.finish(err)
		}
		return nil, io.EOF
	}
	return frame, nil
}

// wait espera o ffmpeg terminar (uma vez só) e devolve o erro dele, se houver.
func (s *ffmpegStream) wait() error {
	s.waitOnce.Do(func() {
		if err := s.cmd.Wait(); err != nil {
			s.waitErr = fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(s.stderr.String()))
		}
	})
	return s.waitErr
}

func (s *ffmpegStream) Close() {
	s.cancel() // mata o ffmpeg, se ainda estiver rodando
	s.finish(nil)
}

func (s *ffmpegStream) finish(err error) {
	s.once.Do(func() {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		s.cancel()
		close(s.done)
		// Recolhe o processo (se foi morto pelo cancel, ele sai logo).
		go func() { _ = s.wait() }()
	})
}

func (s *ffmpegStream) Done() <-chan struct{} { return s.done }

func (s *ffmpegStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
