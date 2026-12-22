package music

import (
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// sineFile gera um arquivo de áudio de teste (seno de 440 Hz) com o ffmpeg.
func sineFile(t *testing.T, seconds string) string {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não instalado")
	}
	path := filepath.Join(t.TempDir(), "seno.wav")
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "sine=frequency=440:duration="+seconds, path).CombinedOutput()
	if err != nil {
		t.Fatalf("gerando áudio: %v: %s", err, out)
	}
	return path
}

func TestFFmpegStream(t *testing.T) {
	s, err := FFmpegStream(sineFile(t, "1"))
	if err != nil {
		t.Fatal(err)
	}

	frames := 0
	for {
		f, err := s.ProvideOpusFrame()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(f) == 0 || len(f) > 1275 { // 1275 = maior quadro Opus possível
			t.Fatalf("quadro com tamanho inválido: %d", len(f))
		}
		frames++
	}

	// 1 s de áudio em quadros de 20 ms = 50 quadros (o codificador pode
	// acrescentar um ou dois no fim).
	if frames < 50 || frames > 53 {
		t.Errorf("quadros = %d, esperava ~50", frames)
	}
	select {
	case <-s.Done():
	default:
		t.Error("Done deveria estar fechado no fim da música")
	}
	if err := s.Err(); err != nil {
		t.Errorf("Err = %v", err)
	}
	// Depois do fim, continua devolvendo EOF (o envio da disgo segue chamando).
	if _, err := s.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Errorf("depois do fim: %v", err)
	}
}

func TestFFmpegStreamClose(t *testing.T) {
	s, err := FFmpegStream(sineFile(t, "30"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ProvideOpusFrame(); err != nil {
		t.Fatal(err)
	}

	s.Close() // pular a música
	select {
	case <-s.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Done não fechou depois do Close")
	}
	if _, err := s.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Errorf("depois do Close: %v", err)
	}
	s.Close() // fechar de novo não pode travar nem dar panic
}

func TestFFmpegStreamArquivoInexistente(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não instalado")
	}
	s, err := FFmpegStream(filepath.Join(t.TempDir(), "nao-existe.webm"))
	if err != nil {
		t.Fatal(err) // o ffmpeg inicia; o erro aparece na leitura
	}
	if _, err := s.ProvideOpusFrame(); !errors.Is(err, io.EOF) {
		t.Fatalf("esperava EOF, veio %v", err)
	}
	<-s.Done()
	if s.Err() == nil {
		t.Error("Err deveria explicar a falha do ffmpeg")
	}
}
