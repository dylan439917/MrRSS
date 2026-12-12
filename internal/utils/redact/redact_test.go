package redact

import (
	"bytes"
	"testing"
)

func TestString(t *testing.T) {
	for in, want := range map[string]string{
		`Get "https://rss.example:8444/twitter/user/x?key=s3cr3t-Value": dial tcp`: `Get "https://rss.example:8444/twitter/user/x?key=***": dial tcp`,
		"https://h/r?limit=5&key=abc&format=atom":                                  "https://h/r?limit=5&key=***&format=atom",
		"https://h/r?KEY=abc#frag":                                                 "https://h/r?KEY=***#frag",
		`{"url":"https://h/r?a=1&key=abc"}`:                                        `{"url":"https://h/r?a=1&key=***"}`,
		"https://h/r?code=0a1b&access_token=x&api_key=y&token=z":                   "https://h/r?code=***&access_token=***&api_key=***&token=***",
		"monkey=banana keyboard=1 https://h/r?page=2":                              "monkey=banana keyboard=1 https://h/r?page=2",
	} {
		if got := String(in); got != want {
			t.Errorf("String(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestWriter(t *testing.T) {
	var buf bytes.Buffer
	n, err := Writer(&buf).Write([]byte("feed https://h/r?key=abc\n"))
	if err != nil || n != len("feed https://h/r?key=abc\n") {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if buf.String() != "feed https://h/r?key=***\n" {
		t.Fatalf("got %q", buf.String())
	}
}

func TestSecret(t *testing.T) {
	Secret("short")
	Secret("tok-0123456789abcdef")
	if got := String("Access token: tok-0123456789abcdef; short"); got != "Access token: ***; short" {
		t.Fatalf("got %q", got)
	}
}
