// Package guard is the real-data guard (spec 12.8). It fails when files hold
// names, coordinates, phone numbers, email addresses or street addresses
// outside the synthetic vocabulary, or files from a prototype data directory.
//
// What it can and can't see: structured fixture files (JSON under a
// "fixtures" or "testdata" folder) are checked name by name against the
// vocabulary. Free text in tests and docs is checked by shape (phone,
// coordinate, email and address patterns), because a program can't tell an
// unknown first name from an ordinary word.
package guard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Vocabulary is the allowed synthetic vocabulary.
type Vocabulary struct {
	Groups        []string     `json:"groups"`
	Names         []string     `json:"names"`
	PhonePrefixes []string     `json:"phonePrefixes"`
	EmailDomains  []string     `json:"emailDomains"`
	Coordinates   [][2]float64 `json:"coordinates"`
}

// LoadVocabulary reads the vocabulary file.
func LoadVocabulary(path string) (Vocabulary, error) {
	var v Vocabulary
	b, err := os.ReadFile(path)
	if err != nil {
		return v, err
	}
	return v, json.Unmarshal(b, &v)
}

// Finding is one problem.
type Finding struct {
	Path string
	Line int
	Kind string
	Text string
}

func (f Finding) String() string {
	if f.Line == 0 {
		return fmt.Sprintf("%s: %s: %s", f.Path, f.Kind, f.Text)
	}
	return fmt.Sprintf("%s:%d: %s: %s", f.Path, f.Line, f.Kind, f.Text)
}

var (
	phoneRe = regexp.MustCompile(`(?:\+?\d{1,3}[ .-]?)?(?:\(\d{3}\)|\d{3})[ .-]\d{3}[ .-]\d{4}\b|\+\d{8,15}\b`)
	coordRe = regexp.MustCompile(`(-?\d{1,3}\.\d{3,})\s*,\s*(-?\d{1,3}\.\d{3,})`)
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)`)
	addrRe  = regexp.MustCompile(`\b\d{1,5} [A-Z][a-z]+(?: [A-Z][a-z]+)? (?:Street|St|Avenue|Ave|Road|Rd|Lane|Ln|Drive|Dr|Boulevard|Blvd|Court|Ct|Way)\b`)

	nameKeys = map[string]bool{"displayName": true, "name": true, "firstName": true, "lastName": true, "fullName": true, "nickname": true}

	skipDirs  = map[string]bool{".git": true, "node_modules": true, "dist": true, "build": true, ".gradle": true}
	skipFiles = map[string]bool{"pnpm-lock.yaml": true, "package-lock.json": true, "go.sum": true}
	// Folders that hold files from a prototype data directory.
	dataDirs  = map[string]bool{"data": true, "famlogic-data": true, "prototype-data": true}
	dataExts  = []string{".db", ".sqlite", ".sqlite3", ".db-wal", ".db-shm"}
	reservedT = []string{".test", ".invalid", ".example", ".localhost"}
)

// Scan walks root and returns every finding, sorted. vocabPath is skipped.
func Scan(root, vocabPath string, v Vocabulary) ([]Finding, error) {
	var out []Finding
	vocabAbs, _ := filepath.Abs(vocabPath)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			if dataDirs[d.Name()] {
				out = append(out, Finding{Path: rel, Kind: "prototype data directory", Text: "folder " + d.Name()})
				return filepath.SkipDir
			}
			return nil
		}
		if abs, _ := filepath.Abs(p); abs == vocabAbs || skipFiles[d.Name()] || strings.Contains(d.Name(), ".gen.") {
			return nil
		}
		for _, ext := range dataExts {
			if strings.HasSuffix(d.Name(), ext) {
				out = append(out, Finding{Path: rel, Kind: "prototype data file", Text: d.Name()})
				return nil
			}
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) > 2<<20 || bytes.IndexByte(b, 0) >= 0 {
			return nil // unreadable, huge or binary
		}
		out = append(out, ScanText(rel, string(b), v)...)
		if strings.HasSuffix(rel, ".json") && structured(rel) {
			out = append(out, scanNames(rel, b, v)...)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	return out, err
}

func structured(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if seg == "fixtures" || seg == "testdata" {
			return true
		}
	}
	return false
}

// ScanText checks free text for phone numbers, coordinates, email addresses
// and street addresses outside the vocabulary.
func ScanText(path, text string, v Vocabulary) []Finding {
	var out []Finding
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		for _, m := range phoneRe.FindAllString(line, -1) {
			if !allowedPhone(m, v) {
				out = append(out, Finding{path, n, "phone number", m})
			}
		}
		for _, m := range coordRe.FindAllStringSubmatch(line, -1) {
			lat, _ := strconv.ParseFloat(m[1], 64)
			lon, _ := strconv.ParseFloat(m[2], 64)
			if math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && !allowedCoord(lat, lon, v) {
				out = append(out, Finding{path, n, "coordinates", m[0]})
			}
		}
		for _, m := range emailRe.FindAllStringSubmatch(line, -1) {
			if !allowedDomain(m[1], v) {
				out = append(out, Finding{path, n, "email address", m[0]})
			}
		}
		for _, m := range addrRe.FindAllString(line, -1) {
			out = append(out, Finding{path, n, "street address", m})
		}
	}
	return out
}

func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func allowedPhone(m string, v Vocabulary) bool {
	d := digits(m)
	for _, p := range v.PhonePrefixes {
		pd := digits(p)
		if strings.HasPrefix(d, pd) || strings.HasPrefix(strings.TrimPrefix(d, "1"), pd) {
			return true
		}
	}
	return false
}

func allowedCoord(lat, lon float64, v Vocabulary) bool {
	for _, c := range v.Coordinates {
		if math.Abs(lat-c[0]) < 1e-9 && math.Abs(lon-c[1]) < 1e-9 {
			return true
		}
	}
	return false
}

func allowedDomain(d string, v Vocabulary) bool {
	d = strings.ToLower(d)
	for _, a := range v.EmailDomains {
		if d == a {
			return true
		}
	}
	for _, s := range reservedT {
		if strings.HasSuffix(d, s) {
			return true
		}
	}
	return false
}

// scanNames checks every name-like value in a structured fixture file.
func scanNames(path string, b []byte, v Vocabulary) []Finding {
	var doc any
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	allowed := map[string]bool{}
	for _, s := range append(append([]string{}, v.Names...), v.Groups...) {
		allowed[s] = true
	}
	var out []Finding
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			for k, val := range t {
				if s, ok := val.(string); ok && nameKeys[k] && !allowed[s] {
					out = append(out, Finding{Path: path, Kind: "name outside the synthetic vocabulary", Text: k + " = " + s})
				}
				walk(val)
			}
		case []any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(doc)
	return out
}
