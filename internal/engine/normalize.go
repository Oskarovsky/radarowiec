package engine

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// Fingerprint builds a stable product key from name + unit (+ optional EAN).
func Fingerprint(name, unit, ean string) string {
	ean = strings.TrimSpace(ean)
	if ean != "" {
		return "ean:" + ean
	}
	return "n:" + NormalizeName(name) + "|u:" + NormalizeName(unit)
}

func NormalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	out = nonAlnum.ReplaceAllString(out, " ")
	return strings.Join(strings.Fields(out), " ")
}
