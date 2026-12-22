// Package music baixa músicas do YouTube/YouTube Music (yt-dlp), converte
// para Opus (ffmpeg) e toca em canais de voz do Discord, com uma fila por
// servidor.
package music

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrInvalidURL indica um link que não é do YouTube/YouTube Music.
var ErrInvalidURL = errors.New("link inválido: use um link do YouTube ou YouTube Music")

// urlPattern acha links no texto (com ou sem os <> que o Discord usa para
// esconder a prévia).
var urlPattern = regexp.MustCompile(`https?://[^\s<>]+`)

// FindURLs devolve os links que aparecem no texto, na ordem, sem pontuação
// grudada no fim ("ouve essa https://youtu.be/x!" → "https://youtu.be/x").
func FindURLs(text string) []string {
	found := urlPattern.FindAllString(text, -1)
	for i, u := range found {
		found[i] = strings.TrimRight(u, ".,!?)")
	}
	return found
}

// allowedHosts são os domínios aceitos para tocar música.
var allowedHosts = map[string]bool{
	"youtube.com":       true,
	"www.youtube.com":   true,
	"m.youtube.com":     true,
	"music.youtube.com": true,
	"youtu.be":          true,
}

// NormalizeURL valida um link do YouTube/YouTube Music e o devolve limpo.
// Aceita o formato <link> que o Discord usa para esconder a prévia.
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(strings.TrimPrefix(raw, "<"), ">")

	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !allowedHosts[strings.ToLower(u.Hostname())] {
		return "", ErrInvalidURL
	}
	return u.String(), nil
}

// Track é uma música baixada e pronta para tocar.
type Track struct {
	Title string
	URL   string
	// Path é o arquivo de áudio baixado. Apagado com Cleanup.
	Path string
	// RequestedBy é o nome de quem pediu.
	RequestedBy string

	// dir é a pasta temporária só deste download (apagada com Cleanup).
	dir string
}

// Cleanup apaga o arquivo baixado.
func (t Track) Cleanup() {
	switch {
	case t.dir != "":
		_ = os.RemoveAll(t.dir)
	case t.Path != "":
		_ = os.Remove(t.Path)
	}
}

// downloadPrefix nomeia as pastas temporárias de cada download.
const downloadPrefix = "dl-"

// CleanLeftovers apaga downloads que sobraram de uma execução anterior
// (ex.: o bot foi encerrado no meio de uma música).
func (d Downloader) CleanLeftovers() {
	leftovers, _ := filepath.Glob(filepath.Join(d.Dir, downloadPrefix+"*"))
	for _, dir := range leftovers {
		_ = os.RemoveAll(dir)
	}
}

// Downloader baixa o áudio de músicas usando o yt-dlp.
type Downloader struct {
	// Dir é a pasta onde os arquivos são salvos.
	Dir string
	// MaxFileSize limita o tamanho do download, no formato do yt-dlp (ex.: "100M").
	MaxFileSize string
	// Bin é o executável do yt-dlp (padrão "yt-dlp").
	Bin string
}

// Download baixa só o áudio do link (que deve vir de NormalizeURL).
// Playlists são ignoradas: só a música do link é baixada.
func (d Downloader) Download(ctx context.Context, link string) (Track, error) {
	bin := d.Bin
	if bin == "" {
		bin = "yt-dlp"
	}
	if err := os.MkdirAll(d.Dir, 0o755); err != nil {
		return Track{}, fmt.Errorf("criando pasta de downloads: %w", err)
	}
	// Uma pasta por download: a mesma música pedida duas vezes não
	// compartilha arquivo (senão a primeira apagaria o da segunda).
	dir, err := os.MkdirTemp(d.Dir, downloadPrefix+"*")
	if err != nil {
		return Track{}, fmt.Errorf("criando pasta do download: %w", err)
	}
	t, err := d.download(ctx, bin, dir, link)
	if err != nil {
		_ = os.RemoveAll(dir)
		return Track{}, err
	}
	return t, nil
}

func (d Downloader) download(ctx context.Context, bin, dir, link string) (Track, error) {
	args := []string{
		"--no-playlist",
		"--no-progress",
		"--quiet",
		"--no-warnings",
		// Opus primeiro: é o formato do Discord, menor e sem perda extra.
		"-f", "bestaudio[acodec=opus]/bestaudio/best",
		"-o", filepath.Join(dir, "%(id)s.%(ext)s"),
		// Depois de baixar, imprime o título e o caminho do arquivo.
		"--print", "after_move:%(title)s",
		"--print", "after_move:filepath",
		"--no-simulate",
	}
	if d.MaxFileSize != "" {
		args = append(args, "--max-filesize", d.MaxFileSize)
	}
	// "--" impede que um link começando com "-" vire opção do yt-dlp.
	args = append(args, "--", link)

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Track{}, fmt.Errorf("yt-dlp falhou: %w: %s", err, lastLine(stderr.String()))
	}

	title, path, err := parseDownloadOutput(stdout.String())
	if err != nil {
		// Ex.: arquivo maior que MaxFileSize (o yt-dlp pula sem dar erro).
		return Track{}, fmt.Errorf("%w (%s)", err, lastLine(stderr.String()))
	}
	return Track{Title: title, URL: link, Path: path, dir: dir}, nil
}

// parseDownloadOutput lê as duas linhas impressas pelo yt-dlp: título e caminho.
func parseDownloadOutput(out string) (title, path string, err error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[len(lines)-1]) == "" {
		return "", "", errors.New("yt-dlp não baixou nada (música grande demais ou indisponível?)")
	}
	path = strings.TrimSpace(lines[len(lines)-1])
	title = strings.TrimSpace(lines[len(lines)-2])
	return title, path, nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return s[i+1:]
	}
	return s
}
