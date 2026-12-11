// Package redact hides access keys and tokens carried in URL query strings,
// such as RSSHub's ?key=, before text reaches logs or error messages.
package redact

import (
	"io"
	"regexp"
)

// secretParam matches the value of a query parameter that commonly carries a
// credential. The parameter must follow "?" or "&" (also JSON-escaped), so
// ordinary words such as "monkey=" are left alone.
var secretParam = regexp.MustCompile(`(?i)((?:[?&]|\\u0026|&amp;)(?:key|code|access_?key|api_?key|token|access_?token|auth|password|passwd)=)[^&\s"'<>\\#]+`)

// Mask is what a hidden value is replaced with.
const Mask = "***"

// String returns s with credential values in URLs masked.
func String(s string) string {
	return secretParam.ReplaceAllString(s, "${1}"+Mask)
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
