package slug

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// FromName gera um slug URL-safe sem acento, em minúsculas e com hífen.
// Exemplo: "Herval d'Oeste" -> "herval-d-oeste", "São José" -> "sao-jose".
func FromName(name string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	normalized, _, err := transform.String(t, strings.TrimSpace(name))
	if err != nil {
		normalized = strings.TrimSpace(name)
	}
	normalized = strings.ToLower(normalized)

	var b strings.Builder
	b.Grow(len(normalized))
	prevDash := false
	for _, r := range normalized {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}
