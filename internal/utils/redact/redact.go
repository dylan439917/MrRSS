// Package redact hides access keys and tokens carried in URL query strings,
// such as RSSHub's ?key=, before text reaches logs or error messages.
package redact

import (
	"io"
	"regexp"
	"strings"
	"sync"
)

// secretParam matches the value of a query parameter that commonly carries a
// credential. The parameter must follow "?" or "&" (also JSON-escaped), so
// ordinary words such as "monkey=" are left alone.
var secretParam = regexp.MustCompile(`(?i)((?:[?&]|\\u0026|&amp;)(?:key|code|access_?key|api_?key|token|access_?token|auth|password|passwd)=)[^&\s"'<>\\#]+`)

// Mask is what a hidden value is replaced with.
const Mask = "***"

var (
	secretsMu sync.RWMutex
	secrets   []string
)

// Secret registers a value that must never appear in masked text, such as
// the server's access token. Values shorter than 8 characters are ignored.
func Secret(value string) {
	if len(value) < 8 {
		return
	}
	secretsMu.Lock()
	defer secretsMu.Unlock()
	secrets = append(secrets, value)
}

// String returns s with credential values in URLs, and registered secrets,
// masked.
func String(s string) string {
	s = secretParam.ReplaceAllString(s, "${1}"+Mask)
	secretsMu.RLock()
	defer secretsMu.RUnlock()
	for _, secret := range secrets {
		s = strings.ReplaceAll(s, secret, Mask)
	}
	return s
}

type writer struct{ w io.Writer }

func (r writer) Write(p []byte) (int, error) {
	if _, err := r.w.Write([]byte(String(string(p)))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Writer masks everything written through it; used for the application log.
func Writer(w io.Writer) io.Writer { return writer{w} }
