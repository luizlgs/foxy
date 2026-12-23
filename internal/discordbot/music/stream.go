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

type Stream interface {
	ProvideOpusFrame() ([]byte, error)
	Close()
	Done() <-chan struct{}
	Err() error
}

type StreamFunc func(path string) (Stream, error)

type ffmpegStream struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	ogg    *oggReader
	stderr *bytes.Buffer

	once sync.Once
	done chan struct{}
	mu   sync.Mutex
	err  error

	waitOnce sync.Once
	waitErr  error
}

func FFmpegStream(path string) (Stream, error) {
	return newFFmpegStream("ffmpeg", path)
}

func newFFmpegStream(bin, path string) (*ffmpegStream, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin,
		"-hide_banner", "-loglevel", "error",
		"-i", path,
		"-vn",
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

func (s *ffmpegStream) wait() error {
	s.waitOnce.Do(func() {
		if err := s.cmd.Wait(); err != nil {
			s.waitErr = fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(s.stderr.String()))
		}
	})
	return s.waitErr
}

func (s *ffmpegStream) Close() {
	s.cancel()
	s.finish(nil)
}

func (s *ffmpegStream) finish(err error) {
	s.once.Do(func() {
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		s.cancel()
		close(s.done)
		go func() { _ = s.wait() }()
	})
}

func (s *ffmpegStream) Done() <-chan struct{} { return s.done }

func (s *ffmpegStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
