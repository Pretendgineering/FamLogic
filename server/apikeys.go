package main

// Assistant: API keys for AI agents (a Hermes agent, a local Ollama tool, a script).
// An admin makes a key in the console with a name and the scopes it may use; the
// key is shown once and stored hashed; every use is logged and it can be revoked
// at any time. An agent sends it as "Authorization: Bearer fl_...". It acts as a
// grown-up of the family called by the key's name ("Assistant asked Sam to unload
// the dishwasher"), limited to its scopes. The rules agents should follow are in
// the vault guide (AGENTS.md), and the API is described at /api/v1/openapi.json.

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base32"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// keysData is what AI & API access keeps in the data file (store.go).
type keysData struct {
	// Assistant: API keys for AI agents, and their recent uses (see apikeys.go).
	APIKeys []*APIKey `json:"apiKeys,omitempty"`
	KeyLog  []KeyUse  `json:"keyLog,omitempty"`
}

//go:embed openapi.json
var openAPISpec []byte

// APIKey is one agent's key.
type APIKey struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Hash     string   `json:"hash"`   // sha256 of the key
	Prefix   string   `json:"prefix"` // the first characters, to tell keys apart
	Scopes   []string `json:"scopes"`
	Created  int64    `json:"created"`
	LastUsed int64    `json:"lastUsed,omitempty"`
	Uses     int      `json:"uses,omitempty"`
	Expires  int64    `json:"expires,omitempty"` // unix ms; 0 = never
	// Member: the person the key acts as (their own agent: Hermes as their personal steward),
	// with their permissions and their own things; "" = the family's agent, a grown-up called by
	// the key's name. Made by an admin, or by a grown-up for themselves.
	Member string `json:"member,omitempty"`
}

// KeyUse is one request made with a key (the latest few hundred are kept).
type KeyUse struct {
	Time   int64  `json:"time"`
	Key    string `json:"key"` // key id
	Method string `json:"method"`
	Path   string `json:"path"`
}

// What a key can be allowed to do.
var keyScopes = []struct{ ID, Text string }{
	{"people", "See who's in the family (names, roles, stars), not where they are"},
	{"chores", "See, add, change and tick off chores (Chores), and give or spend stars"},
	{"calendar", "See and change the family calendar (Calendar)"},
	{"lists", "See, add to and tick off lists and to-dos (To-Do)"},
	{"feed", "Read the family feed (who arrived where, who did which chore)"},
	{"board", "Read the Bulletin Board, and post on it as the key's grown-up"},
	{"location", "See where everyone is (the map)"},
	{"meals", "See and plan meals, and save recipes (Meals)"},
	{"profiles", "See and change people's profiles (Profiles: allergies, medicines, contacts)"},
	{"vehicles", "See and look after Maintenance: vehicles, appliances and other things, fill-ups and services"},
	{"home", "See and change the home's profile (Home care)"},
	{"tv", "Quiet time and messages on the TV (Family display)"},
	{"meetings", "See and make family meetings (Meetings)"},
	{"progress", "See and add to the Progress Tracker (savings, reading minutes…)"},
	{"budget", "See and change bills and the budget"},
	{"chat", "Read and send chat messages (as the person the key is for, in their chats)"},
	{"notes", "Read and write any note in the vault"},
}

const keyPrefix = "fl_"

// scopesFor are the scopes a request may be made with (any one will do), or none if keys can't
// use it at all (admin pages, devices, sign-in, SOS). Older areas keep the scope they first had
// (meals and recipes came under lists), so keys made then keep working.
func scopesFor(method, path string) []string {
	under := func(prefixes ...string) bool {
		for _, p := range prefixes {
			if path == p || strings.HasPrefix(path, p+"/") || strings.HasPrefix(path, p+"?") {
				return true
			}
		}
		return false
	}
	switch {
	case path == "/api/v1/people", under("/api/reminders"):
		return []string{"people"}
	case under("/api/chores", "/api/rewards", "/api/habits", "/api/barters"), strings.HasPrefix(path, "/api/members/") && strings.HasSuffix(path, "/stars"):
		return []string{"chores"}
	case under("/api/events", "/api/calendar"):
		return []string{"calendar"}
	case under("/api/lists", "/api/routines", "/api/tasks"):
		return []string{"lists"}
	case under("/api/meals", "/api/recipes"):
		return []string{"lists", "meals"}
	case under("/api/pantry"):
		return []string{"meals"}
	case under("/api/fridge", "/api/board"):
		return []string{"board", "meals"} // the sticky note was under Meals before it grew into the board
	case path == "/api/feed":
		return []string{"feed"}
	case path == "/api/members" && method == http.MethodGet, under("/api/places"):
		return []string{"location"}
	case under("/api/vehicles", "/api/assets", "/api/maintenance"):
		return []string{"vehicles"}
	case under("/api/home"):
		return []string{"home"}
	case under("/api/profiles"):
		return []string{"profiles"}
	case under("/api/meetings"):
		return []string{"meetings"}
	case under("/api/progress"):
		return []string{"progress"}
	case under("/api/budget"):
		return []string{"budget"}
	case under("/api/chat"):
		return []string{"chat"}
	}
	return nil
}

func hashKey(k string) string {
	sum := sha256.Sum256([]byte(k))
	return hex.EncodeToString(sum[:])
}

// CreateKey makes a key; the plain key is returned only this once.
func (s *Store) CreateKey(name string, scopes []string, days int, member string) (APIKey, string, error) {
	b := make([]byte, 20)
	rand.Read(b)
	plain := keyPrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
	k := APIKey{ID: randomString(8), Name: name, Hash: hashKey(plain), Prefix: plain[:7], Scopes: scopes, Created: time.Now().UnixMilli(), Member: member}
	if days > 0 {
		k.Expires = time.Now().AddDate(0, 0, days).UnixMilli()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.APIKeys = append(s.d.APIKeys, &k)
	return k, plain, s.saveLocked()
}

func (s *Store) Keys() []APIKey {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []APIKey{}
	for _, k := range s.d.APIKeys {
		c := *k
		c.Hash = ""
		out = append(out, c)
	}
	return out
}

func (s *Store) RevokeKey(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.d.APIKeys, func(k *APIKey) bool { return k.ID == id })
	if i < 0 {
		return false
	}
	s.d.APIKeys = slices.Delete(s.d.APIKeys, i, i+1)
	_ = s.saveLocked()
	return true
}

// useKey finds a key and logs the use (nil if it's unknown).
func (s *Store) useKey(plain string, r *http.Request) *APIKey {
	h := hashKey(plain)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.d.APIKeys {
		if k.Hash == h {
			if k.Expires > 0 && time.Now().UnixMilli() > k.Expires {
				return nil // expired: as good as revoked
			}
			k.LastUsed = time.Now().UnixMilli()
			k.Uses++
			s.d.KeyLog = append(s.d.KeyLog, KeyUse{Time: k.LastUsed, Key: k.ID, Method: r.Method, Path: r.URL.Path})
			if len(s.d.KeyLog) > 300 {
				s.d.KeyLog = s.d.KeyLog[len(s.d.KeyLog)-300:]
			}
			_ = s.saveLocked()
			c := *k
			return &c
		}
	}
	return nil
}

func (s *Store) KeyLog() []KeyUse {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]KeyUse{}, s.d.KeyLog...)
}

// agentMember is who an agent's requests act as: the person the key is for, or (the family's
// agent) a grown-up named after the key. nil: the person has left the family.
func (s *Server) agentMember(k *APIKey) *Member {
	if k.Member != "" {
		m, ok := s.store.MemberByID(k.Member)
		if !ok || m.Display {
			return nil
		}
		return m
	}
	return &Member{ID: "agent:" + k.ID, Name: k.Name, Role: RoleParent, Color: "#6f5aa8", Emoji: "🤖"}
}

// ownKeyOK: why a key can't be made with these scopes for this person ("" if it can). Chat is
// only for a key that's someone's own (the family's agent isn't in anyone's chats).
func ownKeyOK(member string, scopes []string) string {
	for _, sc := range scopes {
		if !slices.ContainsFunc(keyScopes, func(k struct{ ID, Text string }) bool { return k.ID == sc }) {
			return "unknown scope " + sc
		}
	}
	if len(scopes) == 0 {
		return "choose at least one thing the key may do"
	}
	if member == "" && slices.Contains(scopes, "chat") {
		return "chat is only for a key that's someone's own"
	}
	return ""
}

// agentRequest handles a request made with an API key. Returns false if the
// token isn't a key (so it's checked as a device token).
func (s *Server) agentRequest(w http.ResponseWriter, r *http.Request, token string, h deviceHandler) bool {
	if !strings.HasPrefix(token, keyPrefix) {
		return false
	}
	if !s.store.Modules().Enabled["api"] {
		writeError(w, http.StatusForbidden, "AI & API access is switched off for this family (Settings → Modules)")
		return true
	}
	k := s.store.useKey(token, r)
	if k == nil {
		writeError(w, http.StatusUnauthorized, "unknown, expired or revoked API key")
		return true
	}
	need := scopesFor(r.Method, r.URL.Path)
	if !slices.ContainsFunc(need, func(sc string) bool { return slices.Contains(k.Scopes, sc) }) {
		if len(need) == 0 {
			writeError(w, http.StatusForbidden, "keys can't use this part of FamLogic")
		} else {
			writeError(w, http.StatusForbidden, "this key may not do that (it needs the \""+need[0]+"\" scope)")
		}
		return true
	}
	me := s.agentMember(k)
	if me == nil {
		writeError(w, http.StatusUnauthorized, "the person this key is for has left the family")
		return true
	}
	h(w, r, me)
	return true
}

// ---- HTTP

// GET /api/v1/people: everyone, without locations.
func (s *Server) handlePeople(w http.ResponseWriter, r *http.Request, me *Member) {
	type person struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Role   string `json:"role"`
		Access string `json:"access"`
		Stars  int    `json:"stars"`
		Voice  string `json:"voice,omitempty"`
	}
	out := []person{}
	for _, m := range s.store.Members() {
		out = append(out, person{m.ID, m.Name, m.role(), m.access(), m.Stars, m.Voice})
	}
	writeJSON(w, http.StatusOK, map[string]any{"people": out})
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(openAPISpec)
}

func (s *Server) handleAdminKeys(w http.ResponseWriter, r *http.Request) {
	scopes := []map[string]string{}
	for _, sc := range keyScopes {
		scopes = append(scopes, map[string]string{"id": sc.ID, "text": sc.Text})
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": s.store.Keys(), "scopes": scopes, "log": s.store.KeyLog()})
}

type keyBody struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
	Days   int      `json:"days"`   // 0 = never expires
	Member string   `json:"member"` // whose own it is ("" = the family's agent)
}

func (b keyBody) check() string {
	if n := strings.TrimSpace(b.Name); n == "" || utf8.RuneCountInString(n) > 40 {
		return "give the key a name (who'll use it), up to 40 characters"
	}
	if b.Days < 0 || b.Days > 3650 {
		return "expiry: 0 (never) to 3650 days"
	}
	return ownKeyOK(b.Member, b.Scopes)
}

func (s *Server) handleAdminCreateKey(w http.ResponseWriter, r *http.Request) {
	var body keyBody
	if !readJSON(w, r, &body) {
		return
	}
	if body.Member != "" {
		if m, ok := s.store.MemberByID(body.Member); !ok || !m.may("api/use") {
			writeError(w, http.StatusBadRequest, "a key can be for a grown-up in the family (or the family's agent)")
			return
		}
	}
	if why := body.check(); why != "" {
		writeError(w, http.StatusBadRequest, why)
		return
	}
	k, plain, err := s.store.CreateKey(strings.TrimSpace(body.Name), body.Scopes, body.Days, body.Member)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": plain, "info": k})
}

// ---- a grown-up's own keys (their own agent acting as them)

func (s *Server) ownKeysSetup(w http.ResponseWriter, me *Member) bool {
	if !s.store.Modules().Enabled["api"] {
		writeError(w, http.StatusForbidden, "AI & API access is switched off for this family")
		return false
	}
	if !me.may("api/use") {
		writeError(w, http.StatusForbidden, "keys for an agent of your own are for grown-ups")
		return false
	}
	return true
}

func (s *Server) ownKeys(me *Member) []APIKey {
	out := []APIKey{}
	for _, k := range s.store.Keys() {
		if k.Member == me.ID {
			out = append(out, k)
		}
	}
	return out
}

// GET /api/me/keys: my own keys, the scopes, and the MCP address.
func (s *Server) handleMyKeys(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.ownKeysSetup(w, me) {
		return
	}
	scopes := []map[string]string{}
	for _, sc := range keyScopes {
		scopes = append(scopes, map[string]string{"id": sc.ID, "text": sc.Text})
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": s.ownKeys(me), "scopes": scopes, "mcpURL": s.baseURL(r) + "/mcp"})
}

// POST /api/me/keys {name, scopes, days}: a key for my own agent, acting as me. The plain key is
// in the answer, once.
func (s *Server) handleMakeMyKey(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.ownKeysSetup(w, me) {
		return
	}
	var body keyBody
	if !readJSON(w, r, &body) {
		return
	}
	body.Member = me.ID
	if why := body.check(); why != "" {
		writeError(w, http.StatusBadRequest, why)
		return
	}
	if len(s.ownKeys(me)) >= 10 {
		writeError(w, http.StatusBadRequest, "ten keys is plenty: revoke one first")
		return
	}
	k, plain, err := s.store.CreateKey(strings.TrimSpace(body.Name), body.Scopes, body.Days, me.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": plain, "info": k})
}

// DELETE /api/me/keys/{id}: revoke one of my own keys.
func (s *Server) handleRevokeMyKey(w http.ResponseWriter, r *http.Request, me *Member) {
	if me.Display {
		writeError(w, http.StatusForbidden, "not from a display")
		return
	}
	if !slices.ContainsFunc(s.ownKeys(me), func(k APIKey) bool { return k.ID == r.PathValue("id") }) || !s.store.RevokeKey(r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "no such key of yours")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAdminRevokeKey(w http.ResponseWriter, r *http.Request) {
	if !s.store.RevokeKey(r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "no such key")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
