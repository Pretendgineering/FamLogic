package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

// A stand-in for OpenAI: discovery, keys, the token endpoint, models and the Responses API.
type fakeOpenAI struct {
	srv      *httptest.Server
	key      *rsa.PrivateKey
	nonce    string // the nonce to put in the next ID token
	client   string
	refreshN int
	lastBody map[string]any
	reply    func(body map[string]any) string // SSE for a Responses request
}

func newFakeOpenAI(t *testing.T) *fakeOpenAI {
	f := &fakeOpenAI{client: "oaiapp_test"}
	f.key, _ = rsa.GenerateKey(rand.Reader, 2048)
	b64 := base64.RawURLEncoding.EncodeToString
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"jwks_uri": f.srv.URL + "/jwks", "revocation_endpoint": f.srv.URL + "/revoke"})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "k1", "n": b64(f.key.N.Bytes()), "e": b64(big.NewInt(int64(f.key.E)).Bytes())}}})
	})
	mux.HandleFunc("POST /revoke", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_id") != f.client || r.Form.Get("resource") != siwcResource {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_client"}`)
			return
		}
		out := map[string]any{"access_token": "at", "refresh_token": "rt", "token_type": "Bearer", "expires_in": 3600, "scope": siwcScopes}
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			if r.Form.Get("code") != "the-code" || r.Form.Get("redirect_uri") != siwcRedirect || r.Form.Get("code_verifier") == "" {
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
				return
			}
			out["id_token"] = f.idToken(map[string]any{"iss": f.srv.URL, "sub": "user-1", "aud": f.client, "exp": 9999999999, "nonce": f.nonce, "email": "parent@example.com"})
		case "refresh_token":
			f.refreshN++
			out["access_token"], out["refresh_token"] = fmt.Sprintf("at%d", f.refreshN), fmt.Sprintf("rt%d", f.refreshN)
		}
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"models":[{"slug":"gpt-a","display_name":"GPT A","visibility":"list"},{"slug":"hidden","visibility":"hide"}]}`)
	})
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer at") {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"detail":"no"}`)
			return
		}
		f.lastBody = map[string]any{}
		json.NewDecoder(r.Body).Decode(&f.lastBody)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, f.reply(f.lastBody))
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	oldI, oldA, oldT, oldAPI := siwcIssuer, siwcAuthorize, siwcTokenURL, siwcAPI
	siwcIssuer, siwcAuthorize, siwcTokenURL, siwcAPI = f.srv.URL, f.srv.URL+"/authorize", f.srv.URL+"/token", f.srv.URL+"/v1"
	t.Cleanup(func() { siwcIssuer, siwcAuthorize, siwcTokenURL, siwcAPI = oldI, oldA, oldT, oldAPI })
	return f
}

func (f *fakeOpenAI) idToken(claims map[string]any) string {
	b64 := base64.RawURLEncoding.EncodeToString
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1"})
	p, _ := json.Marshal(claims)
	signing := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(signing))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, sum[:])
	return signing + "." + b64(sig)
}

func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		fmt.Fprintf(&b, "event: x\ndata: %s\n\n", e)
	}
	return b.String()
}

func TestChatGPTPlan(t *testing.T) {
	f := newFakeOpenAI(t)
	e := newEnv(t)
	e.app.cfg.DataDir = t.TempDir()
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})

	// Using it before signing in: refused.
	if st, _ := e.status("PUT", "/api/admin/steward", "", map[string]any{"source": "chatgpt", "model": "gpt-a", "enabled": true}); st != 400 {
		t.Fatalf("chatgpt before sign-in: %d", st)
	}
	// Start: OpenAI's page, first time with the dynamic registration.
	_, out := e.do("POST", "/api/admin/chatgpt/start", "", nil)
	u, _ := url.Parse(out["url"].(string))
	q := u.Query()
	if q.Get("client_id") != "dynamic_agent_client" || q.Get("agent_name_hint") != "FamLogic" || !strings.HasPrefix(q.Get("ext_agent_host_id"), "urn:uuid:") ||
		q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != siwcRedirect || !strings.Contains(q.Get("scope"), siwcPlanScope) {
		t.Fatalf("authorize url: %v", q)
	}
	f.nonce = q.Get("nonce")
	// A different sign-in's address, and a wrong nonce: refused.
	if st, _ := e.status("POST", "/api/admin/chatgpt/finish", "", map[string]string{"url": "http://127.0.0.1:1455/auth/callback?code=the-code&state=nope&client_id=oaiapp_test"}); st != 400 {
		t.Fatalf("wrong state: %d", st)
	}
	f.nonce = "someone-else"
	if st, _ := e.status("POST", "/api/admin/chatgpt/finish", "", map[string]string{"url": "http://127.0.0.1:1455/auth/callback?code=the-code&state=" + q.Get("state") + "&client_id=oaiapp_test"}); st != 502 {
		t.Fatalf("wrong nonce: %d", st)
	}
	// Again, properly.
	_, out = e.do("POST", "/api/admin/chatgpt/start", "", nil)
	u, _ = url.Parse(out["url"].(string))
	q = u.Query()
	f.nonce = q.Get("nonce")
	st, out := e.status("POST", "/api/admin/chatgpt/finish", "", map[string]string{"url": "http://127.0.0.1:1455/auth/callback?code=the-code&scope=x&state=" + q.Get("state") + "&client_id=oaiapp_test"})
	if st != 200 || out["signedIn"] != true || out["plan"] != true || out["email"] != "parent@example.com" {
		t.Fatalf("finish: %d %v", st, out)
	}
	if fi, err := os.Stat(e.app.chatgptFile()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("credentials file: %v %v", fi, err)
	}
	// The second sign-in reuses the issued registration.
	_, out = e.do("POST", "/api/admin/chatgpt/start", "", nil)
	if u, _ := url.Parse(out["url"].(string)); u.Query().Get("client_id") != "oaiapp_test" || u.Query().Get("agent_name_hint") != "" {
		t.Fatalf("reauthorize url: %v", u.Query())
	}
	// Models: only the listed ones.
	_, out = e.do("GET", "/api/admin/chatgpt/models", "", nil)
	if ms := out["models"].([]any); len(ms) != 1 || ms[0].(map[string]any)["id"] != "gpt-a" {
		t.Fatalf("models: %v", out)
	}
	if st, out := e.status("PUT", "/api/admin/steward", "", map[string]any{"source": "chatgpt", "model": "gpt-a", "enabled": true}); st != 200 || out["config"].(map[string]any)["url"] != siwcAPI {
		t.Fatalf("use chatgpt: %d %v", st, out)
	}

	// A turn: a tool call comes back, then (with its result) the answer.
	f.reply = func(b map[string]any) string {
		if b["store"] != false || b["stream"] != true || b["instructions"] == nil || b["temperature"] != nil {
			t.Errorf("request shape: %v", b)
		}
		in := b["input"].([]any)
		if last := in[len(in)-1].(map[string]any); last["type"] == "function_call_output" {
			if prev := in[len(in)-2].(map[string]any); prev["namespace"] != "famlogic" || prev["call_id"] != "c1" {
				t.Errorf("replayed call: %v", prev)
			}
			return sse(`{"type":"response.output_text.delta","delta":"Done"}`,
				`{"type":"response.completed","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"Added milk."}]}],"usage":{"input_tokens":50,"output_tokens":3}}}`)
		}
		tools := b["tools"].([]any)[0].(map[string]any)
		if tools["type"] != "namespace" || len(tools["tools"].([]any)) == 0 {
			t.Errorf("tools: %v", tools)
		}
		return sse(`{"type":"response.completed","response":{"output":[{"type":"reasoning"},{"type":"function_call","call_id":"c1","namespace":"famlogic","name":"open_skill","arguments":"{\"skill\":\"lists\"}"}],"usage":{"input_tokens":40,"output_tokens":9}}}`)
	}
	var stats turnStats
	msgs := []llmMsg{{Role: "system", Content: "be brief"}, {Role: "user", Content: "add milk"}}
	tools := []map[string]any{{"type": "function", "function": map[string]any{"name": "open_skill", "description": "d", "parameters": map[string]any{"type": "object"}}}}
	ep := AssistantEndpoint{URL: siwcAPI, Model: "gpt-a", Source: "chatgpt"}
	m, err := e.app.callModel(context.Background(), ep, map[string]any{"model": "gpt-a", "messages": msgs, "tools": tools, "temperature": 0.2}, &stats)
	if err != nil || len(m.ToolCalls) != 1 || m.ToolCalls[0].Function.Name != "open_skill" || m.ToolCalls[0].Namespace != "famlogic" {
		t.Fatalf("first round: %+v %v", m, err)
	}
	msgs = append(msgs, llmMsg{Role: "assistant", ToolCalls: m.ToolCalls}, llmMsg{Role: "tool", ToolCallID: "c1", Content: "ok"})
	m, err = e.app.callModel(context.Background(), ep, map[string]any{"model": "gpt-a", "messages": msgs, "tools": tools}, &stats)
	if err != nil || m.Content != "Added milk." || stats.Prompt != 90 || stats.Completion != 12 {
		t.Fatalf("second round: %+v %v %+v", m, err, stats)
	}
	// A usage limit reads plainly.
	f.reply = func(map[string]any) string {
		return sse(`{"type":"response.failed","response":{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"x"}}}`)
	}
	if _, err := e.app.callModel(context.Background(), ep, map[string]any{"model": "gpt-a", "messages": msgs}, &stats); err == nil || !strings.Contains(err.Error(), "usage limit") {
		t.Fatalf("limit: %v", err)
	}
	// An access token about to run out is renewed first (and the new refresh token kept).
	c := e.app.loadChatGPT()
	c.ExpiresAt = 0
	e.app.saveChatGPT(c)
	if tok, err := e.app.chatgptToken(context.Background()); err != nil || tok != "at1" || e.app.loadChatGPT().RefreshToken != "rt1" {
		t.Fatalf("refresh: %q %v", tok, err)
	}
	// Sign out: tokens gone, registration and host kept, Steward no longer pointed at it.
	host := e.app.loadChatGPT().HostID
	e.do("DELETE", "/api/admin/chatgpt", "", nil)
	if c := e.app.loadChatGPT(); c.signedIn() || c.ClientID != "oaiapp_test" || c.HostID != host {
		t.Fatalf("after sign-out: %+v", c)
	}
	if a := e.app.store.Assistant(); a.Source == "chatgpt" {
		t.Fatalf("still on chatgpt: %+v", a)
	}
}
