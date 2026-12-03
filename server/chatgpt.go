package main

// Steward on the family's own ChatGPT plan (Plus or Pro), through OpenAI's "Sign in with ChatGPT"
// for open-source, self-hosted apps: no API key and no API bill; requests count against the plan.
//
// The sign-in is OAuth with PKCE, and OpenAI only sends people back to a loopback address
// (http://127.0.0.1:1455/auth/callback), which on a home server is the browser's own computer, not
// this one. So the console opens OpenAI's page, the person allows FamLogic, their browser lands on a
// page that doesn't load, and they paste that address back into the console; the server, which
// started the sign-in and holds its secrets, finishes it. The tokens stay in the data folder (0600)
// and are refreshed here. Requests go to the Responses API (https://api.openai.com/v1/responses).

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Where OpenAI is (variables so tests can stand in for it).
var (
	siwcIssuer    = "https://auth.openai.com"
	siwcAuthorize = "https://auth.openai.com/api/accounts/authorize"
	siwcTokenURL  = "https://auth.openai.com/api/accounts/oauth/token"
	siwcAPI       = "https://api.openai.com/v1"
)

const (
	siwcRedirect  = "http://127.0.0.1:1455/auth/callback"
	siwcScopes    = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
	siwcPlanScope = "chatgpt.tokens.use.direct"
	siwcResource  = "https://api.openai.com/v1"
	siwcAgentName = "FamLogic"
	siwcUsageURL  = "https://chatgpt.com/settings/usage"
)

// chatgptCreds is the saved sign-in: the registration OpenAI issued for this family's FamLogic, and its tokens.
type chatgptCreds struct {
	Email        string   `json:"email,omitempty"`
	Issuer       string   `json:"issuer,omitempty"`
	Subject      string   `json:"subject,omitempty"`
	ClientID     string   `json:"client_id,omitempty"`
	HostID       string   `json:"ext_agent_host_id"`
	IDToken      string   `json:"id_token,omitempty"`
	AccessToken  string   `json:"access_token,omitempty"`
	RefreshToken string   `json:"refresh_token,omitempty"`
	TokenType    string   `json:"token_type,omitempty"`
	ExpiresIn    int      `json:"expires_in,omitempty"`
	ExpiresAt    int64    `json:"expires_at,omitempty"` // unix seconds
	Scopes       []string `json:"scopes,omitempty"`
	SavedAt      string   `json:"saved_at,omitempty"`
}

func (c *chatgptCreds) signedIn() bool {
	return c != nil && c.AccessToken != "" && c.RefreshToken != ""
}
func (c *chatgptCreds) planOK() bool { return c != nil && slices.Contains(c.Scopes, siwcPlanScope) }

// One sign-in at a time; one refresh at a time (the refresh token rotates).
var siwc struct {
	mu      sync.Mutex
	pending *siwcPending
	refresh sync.Mutex
}

type siwcPending struct {
	State, Nonce, Verifier, ClientID string
	At                               time.Time
}

func (s *Server) chatgptFile() string { return filepath.Join(s.cfg.DataDir, "chatgpt.json") }

func (s *Server) loadChatGPT() *chatgptCreds {
	var c chatgptCreds
	b, err := os.ReadFile(s.chatgptFile())
	if err != nil || json.Unmarshal(b, &c) != nil {
		return &chatgptCreds{}
	}
	return &c
}

func (s *Server) saveChatGPT(c *chatgptCreds) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	_ = os.MkdirAll(filepath.Dir(s.chatgptFile()), 0o755)
	tmp := s.chatgptFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.chatgptFile())
}

func randomURLSafe(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// hostID is this server's stable, opaque id for OpenAI (made once, kept across sign-outs).
func (s *Server) chatgptHostID(c *chatgptCreds) string {
	if c.HostID == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		b[6] = b[6]&0x0f | 0x40
		b[8] = b[8]&0x3f | 0x80
		c.HostID = fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	}
	return c.HostID
}

// GET /api/admin/chatgpt: is the family's ChatGPT plan connected?
func (s *Server) handleChatGPTStatus(w http.ResponseWriter, r *http.Request) {
	c := s.loadChatGPT()
	writeJSON(w, http.StatusOK, map[string]any{"signedIn": c.signedIn(), "plan": c.planOK(), "email": c.Email, "usageURL": siwcUsageURL,
		"inUse": s.store.Assistant().Source == "chatgpt"})
}

// POST /api/admin/chatgpt/start: the address of OpenAI's sign-in page, for this attempt.
func (s *Server) handleChatGPTStart(w http.ResponseWriter, r *http.Request) {
	c := s.loadChatGPT()
	host := s.chatgptHostID(c)
	if err := s.saveChatGPT(c); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save the sign-in")
		return
	}
	p := &siwcPending{State: randomURLSafe(24), Nonce: randomURLSafe(24), Verifier: randomURLSafe(48), ClientID: c.ClientID, At: time.Now()}
	sum := sha256.Sum256([]byte(p.Verifier))
	q := url.Values{
		"response_type":         {"code"},
		"redirect_uri":          {siwcRedirect},
		"scope":                 {siwcScopes},
		"resource":              {siwcResource},
		"state":                 {p.State},
		"nonce":                 {p.Nonce},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"ext_agent_host_id":     {host},
	}
	if c.ClientID == "" { // the first time: OpenAI registers FamLogic for this account
		q.Set("client_id", "dynamic_agent_client")
		q.Set("agent_name_hint", siwcAgentName)
	} else {
		q.Set("client_id", c.ClientID)
		if c.Email != "" {
			q.Set("login_hint", c.Email)
		}
		if c.IDToken != "" {
			q.Set("id_token_hint", c.IDToken)
		}
	}
	siwc.mu.Lock()
	siwc.pending = p
	siwc.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"url": siwcAuthorize + "?" + q.Encode()})
}

// POST /api/admin/chatgpt/finish {url}: the address the browser landed on after allowing FamLogic.
func (s *Server) handleChatGPTFinish(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	siwc.mu.Lock()
	p := siwc.pending
	siwc.mu.Unlock()
	if p == nil || time.Since(p.At) > 15*time.Minute {
		writeError(w, http.StatusBadRequest, "start again with Continue with ChatGPT (that sign-in has expired)")
		return
	}
	raw := strings.TrimSpace(body.URL)
	if i := strings.Index(raw, "?"); i >= 0 {
		raw = raw[i+1:]
	}
	q, err := url.ParseQuery(raw)
	if err != nil || q.Get("state") == "" {
		writeError(w, http.StatusBadRequest, "paste the whole address from the page that didn't load (it starts with http://127.0.0.1:1455)")
		return
	}
	if q.Get("state") != p.State {
		writeError(w, http.StatusBadRequest, "that address is from a different sign-in: start again with Continue with ChatGPT")
		return
	}
	if e := q.Get("error"); e != "" {
		siwc.mu.Lock()
		siwc.pending = nil
		siwc.mu.Unlock()
		if e == "access_denied" {
			writeError(w, http.StatusBadRequest, "FamLogic wasn't allowed to use the ChatGPT plan, so nothing changed")
			return
		}
		writeError(w, http.StatusBadRequest, "ChatGPT said: "+e)
		return
	}
	clientID := p.ClientID
	if got := q.Get("client_id"); got != "" {
		if clientID != "" && got != clientID {
			writeError(w, http.StatusBadRequest, "that sign-in came back for a different registration: start again")
			return
		}
		clientID = got
	}
	if clientID == "" || clientID == "dynamic_agent_client" || q.Get("code") == "" {
		writeError(w, http.StatusBadRequest, "the sign-in didn't finish: start again with Continue with ChatGPT")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, err := siwcTokenRequest(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {q.Get("code")},
		"code_verifier": {p.Verifier},
		"redirect_uri":  {siwcRedirect},
		"resource":      {siwcResource},
	})
	siwc.mu.Lock()
	siwc.pending = nil // a code works once
	siwc.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusBadGateway, "ChatGPT sign-in failed: "+err.Error()+". Start again with Continue with ChatGPT.")
		return
	}
	claims, err := verifyIDToken(ctx, tok.IDToken, clientID, p.Nonce)
	if err != nil {
		writeError(w, http.StatusBadGateway, "ChatGPT's answer didn't check out ("+err.Error()+"): nothing was saved")
		return
	}
	c := s.loadChatGPT()
	if c.Subject != "" && c.ClientID == clientID && c.Subject != claims.Sub {
		writeError(w, http.StatusBadRequest, "that's a different ChatGPT account from the one saved: sign out first")
		return
	}
	c.Email, c.Issuer, c.Subject, c.ClientID = claims.Email, claims.Iss, claims.Sub, clientID
	c.applyTokens(tok)
	if tok.IDToken != "" {
		c.IDToken = tok.IDToken
	}
	if err := s.saveChatGPT(c); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save the sign-in")
		return
	}
	log.Printf("chatgpt: signed in (plan use %v)", c.planOK())
	s.handleChatGPTStatus(w, r)
}

// DELETE /api/admin/chatgpt: sign out (OpenAI is told to end the session; the registration is kept).
func (s *Server) handleChatGPTSignOut(w http.ResponseWriter, r *http.Request) {
	c := s.loadChatGPT()
	confirmed := true
	if c.RefreshToken != "" {
		confirmed = siwcRevoke(r.Context(), c.ClientID, c.RefreshToken) == nil
	}
	c.AccessToken, c.RefreshToken, c.IDToken, c.Scopes, c.ExpiresAt, c.ExpiresIn = "", "", "", nil, 0, 0
	if err := s.saveChatGPT(c); err != nil {
		writeError(w, http.StatusInternalServerError, "could not save")
		return
	}
	if a := s.store.Assistant(); a.Source == "chatgpt" {
		a.Model, a.URL, a.Source = "", "", ""
		_ = s.store.SetAssistant(a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"signedIn": false, "revoked": confirmed})
}

// GET /api/admin/chatgpt/models: the models this ChatGPT account offers.
func (s *Server) handleChatGPTModels(w http.ResponseWriter, r *http.Request) {
	tok, err := s.chatgptToken(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, siwcAPI+"/models", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := assistantClient.Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "couldn't reach ChatGPT: "+err.Error())
		return
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if res.StatusCode != http.StatusOK {
		writeError(w, http.StatusBadGateway, siwcErrorText(res.StatusCode, raw))
		return
	}
	var out struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	_ = json.Unmarshal(raw, &out)
	list := []map[string]string{}
	for _, m := range out.Models {
		if m.Visibility == "list" && m.Slug != "" {
			name := m.DisplayName
			if name == "" {
				name = m.Slug
			}
			list = append(list, map[string]string{"id": m.Slug, "name": name})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": list})
}

// ---- tokens

type siwcTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (c *chatgptCreds) applyTokens(t siwcTokens) {
	c.AccessToken, c.TokenType, c.ExpiresIn = t.AccessToken, t.TokenType, t.ExpiresIn
	if t.RefreshToken != "" {
		c.RefreshToken = t.RefreshToken
	}
	if t.Scope != "" {
		c.Scopes = strings.Fields(t.Scope)
	}
	exp := t.ExpiresIn
	if exp <= 0 {
		exp = 3600
	}
	c.ExpiresAt = time.Now().Unix() + int64(exp)
	c.SavedAt = time.Now().UTC().Format(time.RFC3339)
}

var errSIWCSignedOut = errors.New("the ChatGPT plan isn't connected (sign in under AI Integration)")

type siwcOAuthError struct{ Code, Desc string }

func (e *siwcOAuthError) Error() string {
	if e.Desc != "" {
		return e.Code + ": " + e.Desc
	}
	return e.Code
}

func siwcTokenRequest(ctx context.Context, form url.Values) (siwcTokens, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, siwcTokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := assistantClient.Do(req)
	if err != nil {
		return siwcTokens{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
			Desc  string `json:"error_description"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = fmt.Sprintf("HTTP %d", res.StatusCode)
		}
		return siwcTokens{}, &siwcOAuthError{e.Error, e.Desc}
	}
	var t siwcTokens
	if err := json.Unmarshal(raw, &t); err != nil || t.AccessToken == "" {
		return siwcTokens{}, errors.New("no token in the answer")
	}
	return t, nil
}

func siwcRevoke(ctx context.Context, clientID, refresh string) error {
	revURL := siwcIssuer + "/oauth/revoke"
	if cfg, err := siwcDiscovery(ctx); err == nil && cfg.Revocation != "" {
		revURL = cfg.Revocation
	}
	form := url.Values{"token": {refresh}, "token_type_hint": {"refresh_token"}, "client_id": {clientID}}
	var err error
	for try := 0; try < 3; try++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, revURL, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		var res *http.Response
		res, err = assistantClient.Do(req)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
			err = fmt.Errorf("HTTP %d", res.StatusCode)
			if res.StatusCode < 500 {
				return err
			}
		}
		time.Sleep(time.Duration(try+1) * 500 * time.Millisecond)
	}
	return err
}

// chatgptToken is a usable access token, refreshed first when it's about to run out.
func (s *Server) chatgptToken(ctx context.Context) (string, error) {
	siwc.refresh.Lock()
	defer siwc.refresh.Unlock()
	c := s.loadChatGPT()
	if !c.signedIn() {
		return "", errSIWCSignedOut
	}
	if !c.planOK() {
		return "", errors.New("ChatGPT plan use wasn't allowed at sign-in: sign in again and allow it")
	}
	if time.Now().Unix() < c.ExpiresAt-120 {
		return c.AccessToken, nil
	}
	tok, err := siwcTokenRequest(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {c.ClientID},
		"refresh_token": {c.RefreshToken},
		"resource":      {siwcResource},
	})
	if err != nil {
		var oe *siwcOAuthError
		if errors.As(err, &oe) && slices.Contains([]string{"invalid_grant", "invalid_refresh_token", "token_expired", "refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused"}, oe.Code) {
			c.AccessToken, c.RefreshToken = "", ""
			_ = s.saveChatGPT(c)
			log.Printf("chatgpt: the sign-in ended (%s); sign in again", oe.Code)
			return "", errors.New("the ChatGPT sign-in has ended: sign in again under AI Integration")
		}
		return "", fmt.Errorf("couldn't renew the ChatGPT sign-in: %w", err)
	}
	c.applyTokens(tok)
	if err := s.saveChatGPT(c); err != nil {
		return "", err
	}
	return c.AccessToken, nil
}

// ---- the ID token

type siwcClaims struct {
	Iss   string `json:"iss"`
	Sub   string `json:"sub"`
	Aud   any    `json:"aud"`
	Exp   int64  `json:"exp"`
	Nonce string `json:"nonce"`
	Email string `json:"email"`
}

type siwcConfig struct {
	JWKS       string `json:"jwks_uri"`
	Revocation string `json:"revocation_endpoint"`
}

func siwcDiscovery(ctx context.Context) (siwcConfig, error) {
	var cfg siwcConfig
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, siwcIssuer+"/.well-known/openid-configuration", nil)
	res, err := assistantClient.Do(req)
	if err != nil {
		return cfg, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return cfg, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&cfg)
	return cfg, err
}

// verifyIDToken checks the ID token's RS256 signature against OpenAI's published keys, and its
// issuer, audience (this registration), expiry and nonce (this attempt).
func verifyIDToken(ctx context.Context, tok, clientID, nonce string) (siwcClaims, error) {
	var cl siwcClaims
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return cl, errors.New("no ID token")
	}
	hb, err1 := base64.RawURLEncoding.DecodeString(parts[0])
	pb, err2 := base64.RawURLEncoding.DecodeString(parts[1])
	sig, err3 := base64.RawURLEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return cl, errors.New("a garbled ID token")
	}
	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if json.Unmarshal(hb, &head) != nil || head.Alg != "RS256" {
		return cl, errors.New("an ID token signed an unexpected way")
	}
	cfg, err := siwcDiscovery(ctx)
	if err != nil || cfg.JWKS == "" {
		return cl, errors.New("couldn't fetch OpenAI's keys")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, cfg.JWKS, nil)
	res, err := assistantClient.Do(req)
	if err != nil {
		return cl, errors.New("couldn't fetch OpenAI's keys")
	}
	defer res.Body.Close()
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&set) != nil {
		return cl, errors.New("couldn't read OpenAI's keys")
	}
	var pub *rsa.PublicKey
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (head.Kid != "" && k.Kid != head.Kid) {
			continue
		}
		nb, e1 := base64.RawURLEncoding.DecodeString(k.N)
		eb, e2 := base64.RawURLEncoding.DecodeString(k.E)
		if e1 != nil || e2 != nil {
			continue
		}
		pub = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}
		break
	}
	if pub == nil {
		return cl, errors.New("the ID token's key isn't one of OpenAI's")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig) != nil {
		return cl, errors.New("the ID token's signature is wrong")
	}
	if json.Unmarshal(pb, &cl) != nil {
		return cl, errors.New("a garbled ID token")
	}
	audOK := false
	switch a := cl.Aud.(type) {
	case string:
		audOK = a == clientID
	case []any:
		for _, x := range a {
			if x == clientID {
				audOK = true
			}
		}
	}
	switch {
	case cl.Iss != siwcIssuer:
		return cl, errors.New("the ID token is from someone else")
	case !audOK:
		return cl, errors.New("the ID token is for a different app")
	case cl.Exp < time.Now().Add(-time.Minute).Unix():
		return cl, errors.New("the ID token has expired")
	case cl.Nonce != nonce:
		return cl, errors.New("the ID token is from a different sign-in")
	case cl.Sub == "":
		return cl, errors.New("the ID token names no one")
	}
	return cl, nil
}

// ---- asking the model (Responses API)

// callResponses sends a chat-style request (messages and tools, as callModel builds them) to the
// Responses API on the family's ChatGPT plan, and turns the answer back into the chat shape.
func (s *Server) callResponses(ctx context.Context, ep AssistantEndpoint, req map[string]any, st *turnStats) (llmMsg, error) {
	tok, err := s.chatgptToken(ctx)
	if err != nil {
		return llmMsg{}, err
	}
	body, err := responsesBody(req)
	if err != nil {
		return llmMsg{}, err
	}
	var hide *aliasSet
	if !s.store.Assistant().ShowNames {
		hide = s.aliases()
		body = hide.scrub(body)
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, siwcAPI+"/responses", bytes.NewReader(body))
	if err != nil {
		return llmMsg{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	hr.Header.Set("Authorization", "Bearer "+tok)
	res, err := assistantClient.Do(hr)
	if err != nil {
		if ctx.Err() != nil {
			return llmMsg{}, ctx.Err()
		}
		return llmMsg{}, err
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	res.Body.Close()
	if hide != nil {
		raw = hide.restore(raw)
	}
	if res.StatusCode != http.StatusOK {
		return llmMsg{}, errors.New(siwcErrorText(res.StatusCode, raw))
	}
	return parseResponsesStream(raw, st)
}

// responsesBody: system messages become instructions; turns, calls and results become input items;
// the tools go in one namespace; store off and streaming on (the ChatGPT plan route requires both).
func responsesBody(req map[string]any) ([]byte, error) {
	var msgs []llmMsg
	switch m := req["messages"].(type) {
	case []llmMsg:
		msgs = m
	default:
		b, _ := json.Marshal(m)
		if err := json.Unmarshal(b, &msgs); err != nil {
			return nil, errors.New("couldn't build the request")
		}
	}
	var instructions []string
	input := []map[string]any{}
	for _, m := range msgs {
		switch m.Role {
		case "system":
			instructions = append(instructions, m.Content)
		case "user":
			input = append(input, map[string]any{"role": "user", "content": m.Content})
		case "assistant":
			if strings.TrimSpace(m.Content) != "" {
				input = append(input, map[string]any{"role": "assistant", "content": m.Content})
			}
			for _, tc := range m.ToolCalls {
				item := map[string]any{"type": "function_call", "call_id": tc.ID, "name": tc.Function.Name, "arguments": tc.Function.Arguments}
				if tc.Namespace != "" {
					item["namespace"] = tc.Namespace
				}
				input = append(input, item)
			}
		case "tool":
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
		}
	}
	out := map[string]any{"model": req["model"], "input": input, "store": false, "stream": true}
	if len(instructions) > 0 {
		out["instructions"] = strings.Join(instructions, "\n\n")
	}
	if tools, ok := req["tools"]; ok && tools != nil {
		var chat []struct {
			Function struct {
				Name        string          `json:"name"`
				Description string          `json:"description"`
				Parameters  json.RawMessage `json:"parameters"`
			} `json:"function"`
		}
		b, _ := json.Marshal(tools)
		if err := json.Unmarshal(b, &chat); err != nil {
			return nil, errors.New("couldn't build the request's tools")
		}
		fns := []map[string]any{}
		for _, t := range chat {
			fn := map[string]any{"type": "function", "name": t.Function.Name, "description": t.Function.Description}
			if len(t.Function.Parameters) > 0 {
				fn["parameters"] = t.Function.Parameters
			}
			fns = append(fns, fn)
		}
		if len(fns) > 0 {
			out["tools"] = []map[string]any{{"type": "namespace", "name": "famlogic", "description": "Actions in the family's FamLogic: read and change its lists, chores, calendar and the rest.", "tools": fns}}
		}
	}
	return json.Marshal(out)
}

// parseResponsesStream reads the server-sent events through the final one.
func parseResponsesStream(raw []byte, st *turnStats) (llmMsg, error) {
	type item struct {
		Type      string `json:"type"`
		CallID    string `json:"call_id"`
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
		Arguments string `json:"arguments"`
		Content   []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	type response struct {
		Output []item `json:"output"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Incomplete *struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Usage struct {
			Input   int `json:"input_tokens"`
			Output  int `json:"output_tokens"`
			Details struct {
				Cached int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
		} `json:"usage"`
	}
	var done *response
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev struct {
			Type     string    `json:"type"`
			Response *response `json:"response"`
			Code     string    `json:"code"`
			Message  string    `json:"message"`
			Error    *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "response.completed":
			done = ev.Response
		case "response.failed":
			code, msg := "", ""
			if ev.Response != nil && ev.Response.Error != nil {
				code, msg = ev.Response.Error.Code, ev.Response.Error.Message
			}
			return llmMsg{}, errors.New(siwcCodeText(code, msg))
		case "response.incomplete":
			why := "it stopped early"
			if ev.Response != nil && ev.Response.Incomplete != nil && ev.Response.Incomplete.Reason != "" {
				why = "it stopped early (" + ev.Response.Incomplete.Reason + ")"
			}
			return llmMsg{}, errors.New("ChatGPT didn't finish: " + why)
		case "error":
			code, msg := ev.Code, ev.Message
			if ev.Error != nil {
				code, msg = ev.Error.Code, ev.Error.Message
			}
			return llmMsg{}, errors.New(siwcCodeText(code, msg))
		}
	}
	if done == nil {
		return llmMsg{}, errors.New("ChatGPT's answer was cut off")
	}
	st.Prompt += done.Usage.Input
	st.Completion += done.Usage.Output
	st.Cached += done.Usage.Details.Cached
	m := llmMsg{Role: "assistant"}
	var text []string
	for i, it := range done.Output {
		switch it.Type {
		case "message":
			for _, c := range it.Content {
				if c.Type == "output_text" {
					text = append(text, c.Text)
				}
			}
		case "function_call":
			call := llmToolCall{ID: it.CallID, Type: "function", Namespace: it.Namespace}
			if call.ID == "" {
				call.ID = fmt.Sprintf("call%d", i)
			}
			call.Function.Name, call.Function.Arguments = it.Name, it.Arguments
			m.ToolCalls = append(m.ToolCalls, call)
		}
	}
	m.Content = strings.TrimSpace(strings.Join(text, ""))
	return m, nil
}

// siwcErrorText: a plain sentence for a failed request, keeping what OpenAI said.
func siwcErrorText(status int, raw []byte) string {
	var e struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(raw, &e)
	if e.Error != nil && e.Error.Code != "" {
		return siwcCodeText(e.Error.Code, e.Error.Message)
	}
	msg := e.Detail
	if e.Error != nil && msg == "" {
		msg = e.Error.Message
	}
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
		if len(msg) > 200 {
			msg = msg[:200]
		}
	}
	switch status {
	case http.StatusUnauthorized:
		return "ChatGPT didn't accept the sign-in (" + msg + "): sign in again under AI Integration"
	case http.StatusForbidden:
		return "ChatGPT refused (" + msg + ")"
	case http.StatusServiceUnavailable:
		return "ChatGPT plan use isn't available right now (" + msg + "); try again later"
	}
	return fmt.Sprintf("ChatGPT answered %d: %s", status, msg)
}

func siwcCodeText(code, msg string) string {
	switch code {
	case "subscription_sharing_usage_limit_exceeded":
		return "The ChatGPT plan's usage limit for FamLogic is reached for now. See " + siwcUsageURL
	case "subscription_sharing_user_not_eligible":
		return "This ChatGPT account or workspace can't use its plan in other apps"
	case "subscription_sharing_usage_unavailable", "subscription_sharing_user_unavailable":
		return "ChatGPT couldn't check the plan's usage just now; try again in a little while"
	case "subscription_sharing_invalid_user":
		return "ChatGPT couldn't confirm the account: sign in again under AI Integration"
	case "subscription_sharing_unsupported_capability":
		return "ChatGPT can't do part of this request (" + msg + ")"
	}
	if code == "" {
		code = "an error"
	}
	if msg != "" {
		return "ChatGPT: " + msg + " (" + code + ")"
	}
	return "ChatGPT: " + code
}
