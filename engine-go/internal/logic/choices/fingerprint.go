package choices

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"fraudengine/internal/model/settings"
)

// Fingerprint is short, and the same values always give the same one, in the Python engine too.
func Fingerprint(s settings.Settings) string {
	var text strings.Builder
	write(&text, s.Values())
	sum := sha256.Sum256([]byte(text.String()))
	return hex.EncodeToString(sum[:])[:12]
}

// write is Python's json.dumps(value, sort_keys=True), which Go's own encoder spaces and escapes differently.
func write(out *strings.Builder, value any) {
	switch value := value.(type) {
	case map[string]any:
		out.WriteByte('{')
		for i, key := range slices.Sorted(maps.Keys(value)) {
			separate(out, i)
			writeText(out, key)
			out.WriteString(": ")
			write(out, value[key])
		}
		out.WriteByte('}')
	case []any:
		out.WriteByte('[')
		for i, item := range value {
			separate(out, i)
			write(out, item)
		}
		out.WriteByte(']')
	case string:
		writeText(out, value)
	case int64:
		out.WriteString(strconv.FormatInt(value, 10))
	case bool:
		out.WriteString(strconv.FormatBool(value))
	default:
		panic(fmt.Sprintf("a setting cannot be %T", value)) // merge lets no other type in
	}
}

func separate(out *strings.Builder, position int) {
	if position > 0 {
		out.WriteString(", ")
	}
}

var escapes = map[rune]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\r': `\r`, '\t': `\t`, '\b': `\b`, '\f': `\f`}

func writeText(out *strings.Builder, text string) {
	out.WriteByte('"')
	for _, letter := range text {
		writeLetter(out, letter)
	}
	out.WriteByte('"')
}

func writeLetter(out *strings.Builder, letter rune) {
	if escape, ok := escapes[letter]; ok {
		out.WriteString(escape)
		return
	}
	if letter >= ' ' && letter <= '~' {
		out.WriteRune(letter)
		return
	}
	for _, unit := range utf16.Encode([]rune{letter}) {
		fmt.Fprintf(out, `\u%04x`, unit)
	}
}
