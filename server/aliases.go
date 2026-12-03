package main

// Names kept from the cloud. When the assistant talks to a model in the cloud, each person's name
// goes out as "Person 1", "Person 2"... and the aliases in the answer turn back into names here,
// like NAT for a network. The table is a note in the vault (_FamLogic/Assistant names.md), so it can
// be read and changed: add a row for anything else to keep private (a street, a school), with the
// word to send in its place. Nothing is sent that isn't in the table's real column.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type aliasRow struct{ Alias, Real string }

type aliasSet struct {
	rows   []aliasRow
	out    []*regexp.Regexp // real -> alias
	outTo  []string
	back   *regexp.Regexp // alias -> real
	toReal map[string]string
}

func aliasPath(vaultDir string) string {
	return filepath.Join(vaultDir, "_FamLogic", "Assistant names.md")
}

// aliases reads the table, adding a row for everyone who isn't in it yet, and builds the replacers.
func (s *Server) aliases() *aliasSet {
	var rows []aliasRow
	path := ""
	if s.vault != nil {
		path = aliasPath(s.vault.dir)
		if b, err := os.ReadFile(path); err == nil {
			rows = parseAliasRows(string(b))
		}
	}
	have := map[string]bool{}
	used := map[string]bool{}
	for _, r := range rows {
		have[strings.ToLower(r.Real)] = true
		used[r.Alias] = true
	}
	n, added := 0, false
	for _, m := range s.store.Members() {
		if m.Display || strings.TrimSpace(m.Name) == "" || have[strings.ToLower(m.Name)] {
			continue
		}
		for {
			n++
			if a := fmt.Sprintf("Person %d", n); !used[a] {
				rows = append(rows, aliasRow{a, m.Name})
				used[a] = true
				have[strings.ToLower(m.Name)] = true
				added = true
				break
			}
		}
	}
	if added && path != "" {
		os.MkdirAll(filepath.Dir(path), 0o755)
		writeAtomic(path, []byte(renderAliasRows(rows)))
	}
	return buildAliasSet(rows)
}

func parseAliasRows(text string) []aliasRow {
	var rows []aliasRow
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) < 2 {
			continue
		}
		a, r := strings.TrimSpace(cells[0]), strings.TrimSpace(cells[1])
		if a == "" || r == "" || strings.HasPrefix(a, "---") || strings.EqualFold(a, "Sent instead") {
			continue
		}
		rows = append(rows, aliasRow{a, r})
	}
	return rows
}

func renderAliasRows(rows []aliasRow) string {
	var b strings.Builder
	b.WriteString("# Names kept from the cloud\n\nWhen the assistant uses a model in the cloud, each real word in the right column is sent as the word in the left, and turned back when the answer comes. Add a row to keep anything else private (a street, a school). Change a left word to rename an alias.\n\n| Sent instead | Real |\n|---|---|\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s |\n", r.Alias, r.Real)
	}
	return b.String()
}

func buildAliasSet(rows []aliasRow) *aliasSet {
	a := &aliasSet{rows: rows, toReal: map[string]string{}}
	sorted := append([]aliasRow(nil), rows...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i].Real) > len(sorted[j].Real) })
	for _, r := range sorted {
		a.out = append(a.out, regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])`+regexp.QuoteMeta(r.Real)+`($|[^\p{L}\p{N}])`))
		a.outTo = append(a.outTo, r.Alias)
		a.toReal[r.Alias] = r.Real
	}
	var al []string
	for k := range a.toReal {
		al = append(al, regexp.QuoteMeta(k))
	}
	sort.Slice(al, func(i, j int) bool { return len(al[i]) > len(al[j]) })
	if len(al) > 0 {
		a.back = regexp.MustCompile(`(^|[^\p{L}\p{N}])(` + strings.Join(al, "|") + `)($|[^\p{L}\p{N}])`)
	}
	return a
}

// scrub swaps every real word for its alias (whole words, any case).
func (a *aliasSet) scrub(b []byte) []byte {
	s := string(b)
	for i, re := range a.out {
		to := a.outTo[i]
		// The edges are kept; a second pass catches names that sat right next to each other.
		for k := 0; k < 2; k++ {
			s = re.ReplaceAllString(s, "${1}"+to+"${2}")
		}
	}
	return []byte(s)
}

// restore turns aliases back into the real words.
func (a *aliasSet) restore(b []byte) []byte {
	if a.back == nil {
		return b
	}
	s := string(b)
	for k := 0; k < 2; k++ {
		s = a.back.ReplaceAllStringFunc(s, func(m string) string {
			g := a.back.FindStringSubmatch(m)
			return g[1] + a.toReal[g[2]] + g[3]
		})
	}
	return []byte(s)
}
