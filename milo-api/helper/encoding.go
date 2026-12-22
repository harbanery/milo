package helper

import (
	"strings"
	"unicode/utf8"
)

// cp1252High maps the printable Windows-1252 bytes 0x80-0x9F to their
// Unicode runes. Mojibake text (UTF-8 bytes once decoded as Windows-1252)
// carries these runes where the original had raw bytes, so re-encoding each
// rune back to its Windows-1252 byte reproduces the original UTF-8 stream.
var cp1252High = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85,
	'†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8A,
	'‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92,
	'“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97,
	'˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B, 'œ': 0x9C,
	'ž': 0x9E, 'Ÿ': 0x9F,
}

// mojibakeMarkers are strong signals that a text's UTF-8 bytes were decoded
// as Windows-1252 (DROID.md fix-list: "symbol seperti â†’ diperbaiki jadi
// symbol"). Each marker is the misdecode of a multi-byte UTF-8 lead byte:
// "â€" quotes/dashes/bullets, "â†" arrows, "â„"/"â‰" symbols, "Ã"/"Å"/"Ë"
// accented Latin, "Ð"/"Ñ" Cyrillic-looking pairs, "ï»¿" a BOM, "ï¬"
// ligatures. Indonesian HR documents contain none of these legitimately.
var mojibakeMarkers = []string{
	"â€", "â†", "â„", "â‰", "â¹", "âº",
	"Ã", "Â", "Å", "Ë", "Ð", "Ñ",
	"ï»¿", "ï¬",
}

// looksMojibaked reports whether the text carries any mojibake marker.
func looksMojibaked(text string) bool {
	for _, marker := range mojibakeMarkers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// cp1252Bytes re-encodes every rune to its Windows-1252 byte value. It
// returns nil when any rune is not representable (clean text with real
// Unicode symbols usually fails here, which keeps it untouched).
func cp1252Bytes(text string) []byte {
	out := make([]byte, 0, len(text))
	for _, r := range text {
		switch {
		case r < 0x80 || (r >= 0xA0 && r <= 0xFF):
			out = append(out, byte(r))
		case r >= 0x80 && r <= 0x9F:
			// C1 controls left in the cp1252 undefined slots.
			out = append(out, byte(r))
		default:
			b, ok := cp1252High[r]
			if !ok {
				return nil
			}
			out = append(out, b)
		}
	}
	return out
}

// RepairMojibake fixes document text whose UTF-8 bytes were decoded as
// Windows-1252 by the extractor: "â†’" becomes "→" again, "â€”" becomes
// "—", "â€™" becomes "’", "Â " becomes a non-breaking space, and so on
// (DROID.md fix-list). Applied per extracted document BEFORE chunking so
// chunks, embeddings, and cited snippets all carry clean symbols.
//
// The repair is conservative: text without a marker passes through
// untouched, and the round-trip (runes -> cp1252 bytes -> UTF-8) is only
// accepted when the re-encoded bytes form valid UTF-8 whose decode no longer
// looks mojibaked. Anything else keeps the original text.
func RepairMojibake(text string) string {
	if !looksMojibaked(text) {
		return text
	}
	raw := cp1252Bytes(text)
	if raw == nil || !utf8.Valid(raw) {
		return text
	}
	repaired := string(raw)
	if looksMojibaked(repaired) {
		return text
	}
	return repaired
}
