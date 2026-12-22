// Package vault mirrors eligible shared records to Markdown notes and takes
// validated edits back (spec 02L, DATA-01). The database stays the authority for
// identity, ownership and permission; a note carries content only. A path or a
// front-matter field never supplies permission.
package vault

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// KV is one front-matter line. Value is nil, bool, int, string or []string.
type KV struct {
	Key   string
	Value any
}

// Meta is a note's front matter in file order.
type Meta []KV

// Get returns a value and whether the key is present.
func (m Meta) Get(key string) (any, bool) {
	for _, kv := range m {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return nil, false
}

// String returns a key's value as text; empty when absent or not text.
func (m Meta) String(key string) string {
	v, _ := m.Get(key)
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	}
	return ""
}

var errMeta = errors.New("the front matter is not valid")

func scalar(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case string:
		return quoteIfNeeded(x)
	}
	return "null"
}

func quoteIfNeeded(s string) string {
	if s == "" {
		return `""`
	}
	plain := true
	for i, r := range s {
		if r < 0x20 || r == '"' || r == '\\' || r == '#' || r == ',' || r == '[' || r == ']' || r == ':' && i == len(s)-1 {
			plain = false
		}
	}
	if s != strings.TrimSpace(s) || strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "'") {
		plain = false
	}
	switch s {
	case "null", "~", "true", "false":
		plain = false
	}
	if _, err := strconv.Atoi(s); err == nil {
		plain = false
	}
	if plain {
		return s
	}
	return strconv.Quote(s)
}

// Render writes front matter between --- lines.
func (m Meta) Render() string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, kv := range m {
		if l, ok := kv.Value.([]string); ok {
			parts := make([]string, len(l))
			for i, x := range l {
				parts[i] = quoteIfNeeded(x)
			}
			fmt.Fprintf(&b, "%s: [%s]\n", kv.Key, strings.Join(parts, ", "))
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", kv.Key, scalar(kv.Value))
	}
	b.WriteString("---\n")
	return b.String()
}

func parseScalar(s string) (any, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "", "null", "~":
		return nil, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	if s[0] == '"' {
		u, err := strconv.Unquote(s)
		if err != nil {
			return nil, errMeta
		}
		return u, nil
	}
	if s[0] == '\'' {
		if len(s) < 2 || s[len(s)-1] != '\'' {
			return nil, errMeta
		}
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	return s, nil
}

// splitList splits a flow list body on commas outside quotes.
func splitList(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inQ := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQ != 0:
			cur.WriteByte(c)
			if c == '\\' && inQ == '"' && i+1 < len(s) {
				i++
				cur.WriteByte(s[i])
			} else if c == inQ {
				inQ = 0
			}
		case c == '"' || c == '\'':
			inQ = c
			cur.WriteByte(c)
		case c == ',':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if inQ != 0 {
		return nil, errMeta
	}
	if strings.TrimSpace(cur.String()) != "" || len(out) > 0 {
		out = append(out, cur.String())
	}
	return out, nil
}

// Split separates a note into front matter and body. A note with no front
// matter, or with front matter this reader does not understand, is an error:
// it is flagged for review rather than guessed at.
func Split(text string) (Meta, string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	if !strings.HasPrefix(text, "---\n") {
		return nil, "", fmt.Errorf("%w: the note must start with a --- line", errMeta)
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---\n")
	var head, body string
	switch {
	case strings.HasPrefix(rest, "---\n"):
		head, body = "", rest[4:]
	case end >= 0:
		head, body = rest[:end], rest[end+5:]
	case strings.HasSuffix(rest, "\n---"):
		head, body = strings.TrimSuffix(rest, "\n---"), ""
	default:
		return nil, "", fmt.Errorf("%w: the closing --- line is missing", errMeta)
	}
	var m Meta
	seen := map[string]bool{}
	for _, line := range strings.Split(head, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok || k != strings.TrimSpace(k) || k == "" || strings.ContainsAny(k, " \t[]\"'") {
			return nil, "", fmt.Errorf("%w: %q is not a key: value line", errMeta, line)
		}
		if seen[k] {
			return nil, "", fmt.Errorf("%w: %q appears twice", errMeta, k)
		}
		seen[k] = true
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "[") {
			if !strings.HasSuffix(v, "]") {
				return nil, "", fmt.Errorf("%w: the list for %q is not closed", errMeta, k)
			}
			parts, err := splitList(v[1 : len(v)-1])
			if err != nil {
				return nil, "", fmt.Errorf("%w: the list for %q is not valid", errMeta, k)
			}
			l := make([]string, 0, len(parts))
			for _, p := range parts {
				x, err := parseScalar(p)
				if err != nil {
					return nil, "", fmt.Errorf("%w: the list for %q is not valid", errMeta, k)
				}
				switch t := x.(type) {
				case string:
					l = append(l, t)
				case int:
					l = append(l, strconv.Itoa(t))
				default:
					return nil, "", fmt.Errorf("%w: the list for %q holds only text", errMeta, k)
				}
			}
			m = append(m, KV{k, l})
			continue
		}
		val, err := parseScalar(v)
		if err != nil {
			return nil, "", fmt.Errorf("%w: the value for %q is not valid", errMeta, k)
		}
		m = append(m, KV{k, val})
	}
	return m, strings.TrimPrefix(body, "\n"), nil
}
