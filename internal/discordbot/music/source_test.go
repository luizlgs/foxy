package music

import (
	"errors"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	ok := map[string]string{
		"https://music.youtube.com/watch?v=abc&list=RD": "https://music.youtube.com/watch?v=abc&list=RD",
		"https://www.youtube.com/watch?v=abc":           "https://www.youtube.com/watch?v=abc",
		"https://youtu.be/abc":                          "https://youtu.be/abc",
		"<https://youtube.com/watch?v=abc>":             "https://youtube.com/watch?v=abc",
		"  https://m.youtube.com/watch?v=abc  ":         "https://m.youtube.com/watch?v=abc",
		"https://MUSIC.YOUTUBE.COM/watch?v=abc":         "https://MUSIC.YOUTUBE.COM/watch?v=abc",
	}
	for in, want := range ok {
		got, err := NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}

	bad := []string{
		"",
		"youtube.com/watch?v=abc", // sem esquema
		"ftp://youtube.com/watch?v=abc",
		"https://youtube.com.evil.com/watch?v=abc",
		"https://example.com/musica.mp3",
		"--exec=rm",
		"file:///etc/passwd",
	}
	for _, in := range bad {
		if _, err := NormalizeURL(in); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("%q: esperava ErrInvalidURL, veio %v", in, err)
		}
	}
}

func TestParseDownloadOutput(t *testing.T) {
	title, path, err := parseDownloadOutput("Big Buck Bunny\n/tmp/x/abc.webm\n")
	if err != nil || title != "Big Buck Bunny" || path != "/tmp/x/abc.webm" {
		t.Errorf("got %q, %q, %v", title, path, err)
	}
	if _, _, err := parseDownloadOutput(""); err == nil {
		t.Error("saída vazia deveria dar erro (ex.: arquivo maior que o limite)")
	}
}
