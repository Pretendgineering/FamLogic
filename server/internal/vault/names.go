package vault

import (
	"path/filepath"
	"strings"
	"unicode"
)

// cleanName makes text safe as one file or folder name: readable, no path
// separators or characters Windows refuses, no leading dots, at most 80 runes.
func cleanName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteRune('-')
		case unicode.IsControl(r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	out = strings.Trim(out, ". ")
	if rs := []rune(out); len(rs) > 80 {
		out = strings.TrimRight(string(rs[:80]), ". ")
	}
	if out == "" {
		return "Untitled"
	}
	switch strings.ToUpper(out) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "LPT1":
		return out + " note"
	}
	return out
}

// suffix is the short tail of an id used to tell two same-titled notes apart.
func suffix(id string) string {
	if len(id) > 4 {
		return id[len(id)-4:]
	}
	return id
}

// within reports whether path is inside root, so a crafted name can never
// reach outside the vault.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
