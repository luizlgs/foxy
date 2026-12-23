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

var ErrInvalidURL = errors.New("link inválido: use um link do YouTube ou YouTube Music")

var urlPattern = regexp.MustCompile(`https?://[^\s<>]+`)

func FindURLs(text string) []string {
	found := urlPattern.FindAllString(text, -1)
	for i, u := range found {
		found[i] = strings.TrimRight(u, ".,!?)")
	}
	return found
}

var allowedHosts = map[string]bool{
	"youtube.com":       true,
	"www.youtube.com":   true,
	"m.youtube.com":     true,
	"music.youtube.com": true,
	"youtu.be":          true,
}

func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSuffix(strings.TrimPrefix(raw, "<"), ">")

	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !allowedHosts[strings.ToLower(u.Hostname())] {
		return "", ErrInvalidURL
	}
	return u.String(), nil
}

type Track struct {
	Title       string
	URL         string
	Path        string
	RequestedBy string

	dir string
}

func (t Track) Cleanup() {
	switch {
	case t.dir != "":
		_ = os.RemoveAll(t.dir)
	case t.Path != "":
		_ = os.Remove(t.Path)
	}
}

const downloadPrefix = "dl-"

func (d Downloader) CleanLeftovers() {
	leftovers, _ := filepath.Glob(filepath.Join(d.Dir, downloadPrefix+"*"))
	for _, dir := range leftovers {
		_ = os.RemoveAll(dir)
	}
}

type Downloader struct {
	Dir         string
	MaxFileSize string
	Bin         string
}

func (d Downloader) Download(ctx context.Context, link string) (Track, error) {
	bin := d.Bin
	if bin == "" {
		bin = "yt-dlp"
	}
	if err := os.MkdirAll(d.Dir, 0o755); err != nil {
		return Track{}, fmt.Errorf("criando pasta de downloads: %w", err)
	}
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
		"-f", "bestaudio[acodec=opus]/bestaudio/best",
		"-o", filepath.Join(dir, "%(id)s.%(ext)s"),
		"--print", "after_move:%(title)s",
		"--print", "after_move:filepath",
		"--no-simulate",
	}
	if d.MaxFileSize != "" {
		args = append(args, "--max-filesize", d.MaxFileSize)
	}
	args = append(args, "--", link)

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Track{}, fmt.Errorf("yt-dlp falhou: %w: %s", err, lastLine(stderr.String()))
	}

	title, path, err := parseDownloadOutput(stdout.String())
	if err != nil {
		return Track{}, fmt.Errorf("%w (%s)", err, lastLine(stderr.String()))
	}
	return Track{Title: title, URL: link, Path: path, dir: dir}, nil
}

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
