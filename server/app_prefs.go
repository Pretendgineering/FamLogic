package main

import (
	"maps"
	"strings"
	"unicode/utf8"
)

// App choices kept with a person's account, so a reinstall or a new phone picks them
// straight back up: the theme, the bottom bar, Home's columns and mode, and the modules they
// hid for themselves. Each device still follows the family's switches and the person's
// permissions; these only say what they chose among what they may use.
var appPrefKeys = map[string]int{
	"theme":         40,   // the colour theme's id
	"navTabs":       400,  // the bottom bar's sections, in order
	"navOnHome":     5,    // "true" or "false"
	"stewardSide":   5,    // "left" or "right"
	"homeColumns":   2,    // "2".."5" (empty: the default)
	"homeMode":      10,   // "pages" or "scroll"
	"hiddenModules": 1000, // modules they hid for themselves, comma-separated
	"darkMode":      6,    // "system", "light" or "dark"
	"hobbitMeals":   5,    // Hobbit Door's secret: "true" or "false"
	"stewardInChat": 5,    // "false": no Steward chat at the top of Chat (Steward is still in the corner)
	"voiceSpeed":    4,    // how fast things are read aloud: "0.6" to "1.4" of the usual (empty: the usual)
}

// HomePreset is a saved Home layout a person can switch to (an empty one is allowed).
type HomePreset struct {
	Name  string   `json:"name"`
	Tiles []string `json:"tiles"`
}

const maxHomePresets = 20

// cleanAppPrefs keeps the known keys with sensible values ("" removes one).
func cleanAppPrefs(in map[string]string) (map[string]string, bool) {
	out := map[string]string{}
	for k, v := range in {
		limit, ok := appPrefKeys[k]
		if !ok {
			continue // a newer app's choice this server doesn't know: left out
		}
		v = strings.TrimSpace(v)
		if utf8.RuneCountInString(v) > limit || strings.ContainsAny(v, "\n\r") {
			return nil, false
		}
		out[k] = v
	}
	return out, true
}

func cleanHomePresets(in []HomePreset) ([]HomePreset, bool) {
	if len(in) > maxHomePresets {
		return nil, false
	}
	out := []HomePreset{}
	for _, p := range in {
		name := strings.TrimSpace(p.Name)
		if name == "" || utf8.RuneCountInString(name) > 40 {
			return nil, false
		}
		tiles, ok := cleanHome(p.Tiles)
		if !ok {
			return nil, false
		}
		out = append(out, HomePreset{Name: name, Tiles: tiles})
	}
	return out, true
}

// SetAppPrefs merges someone's app choices ("" removes one).
func (s *Store) SetAppPrefs(id string, prefs map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return ErrNotFound
	}
	// A fresh map each time: copies of the member handed out earlier keep the old one.
	next := maps.Clone(m.AppPrefs)
	if next == nil {
		next = map[string]string{}
	}
	for k, v := range prefs {
		if v == "" {
			delete(next, k)
		} else {
			next[k] = v
		}
	}
	m.AppPrefs = next
	return s.saveLocked()
}

// SetHomePresets replaces someone's saved Home layouts.
func (s *Store) SetHomePresets(id string, presets []HomePreset) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return ErrNotFound
	}
	m.HomePresets = presets
	return s.saveLocked()
}
