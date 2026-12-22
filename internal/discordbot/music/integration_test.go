package music

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

// Baixa e converte uma música de verdade (yt-dlp + ffmpeg + internet). Rode com:
//
//	MUSIC_INTEGRATION=1 go test ./internal/discordbot/music -run Integration -v
//
// Usa o trailer de Big Buck Bunny (Blender Foundation, licença Creative Commons).
func TestIntegrationDownloadAndStream(t *testing.T) {
	if os.Getenv("MUSIC_INTEGRATION") == "" {
		t.Skip("defina MUSIC_INTEGRATION=1 para rodar")
	}
	link, err := NormalizeURL("https://music.youtube.com/watch?v=YE7VzlLtp-4&list=RDAMVM")
	if err != nil {
		t.Fatal(err)
	}

	d := Downloader{Dir: t.TempDir(), MaxFileSize: "100M"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	start := time.Now()
	track, err := d.Download(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("baixou %q em %s: %s", track.Title, time.Since(start).Round(time.Millisecond), track.Path)

	s, err := FFmpegStream(track.Path)
	if err != nil {
		t.Fatal(err)
	}
	// Lê 5 s de áudio (250 quadros) e pula o resto.
	for i := 0; i < 250; i++ {
		if _, err := s.ProvideOpusFrame(); errors.Is(err, io.EOF) {
			t.Fatalf("a música acabou cedo demais (quadro %d): %v", i, s.Err())
		}
	}
	s.Close()
	<-s.Done()

	track.Cleanup()
	if _, err := os.Stat(track.Path); !os.IsNotExist(err) {
		t.Error("Cleanup deveria apagar o arquivo")
	}
}
