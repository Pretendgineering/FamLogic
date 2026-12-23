package cameras

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"net/url"
	"strings"
)

// challenge is a camera's Digest sign-in challenge (RFC 7616), read from its WWW-Authenticate header.
type challenge struct {
	realm, nonce, opaque, algorithm string
	qopAuth                         bool
}

// parseChallenge reads a Digest challenge. ok is false for any other kind (Basic, Bearer, none).
func parseChallenge(header string) (challenge, bool) {
	h := strings.TrimSpace(header)
	if len(h) < 7 || !strings.EqualFold(h[:6], "digest") || h[6] != ' ' {
		return challenge{}, false
	}
	var c challenge
	rest := h[7:]
	for len(rest) > 0 {
		rest = strings.TrimLeft(rest, ", ")
		eq := strings.IndexByte(rest, '=')
		if eq < 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(rest[:eq]))
		rest = rest[eq+1:]
		var val string
		if strings.HasPrefix(rest, `"`) {
			end := 1
			for end < len(rest) && rest[end] != '"' {
				if rest[end] == '\\' {
					end++
				}
				end++
			}
			if end > len(rest) {
				end = len(rest)
			}
			val = strings.ReplaceAll(rest[1:end], `\"`, `"`)
			if end < len(rest) {
				end++
			}
			rest = rest[end:]
		} else {
			end := strings.IndexByte(rest, ',')
			if end < 0 {
				end = len(rest)
			}
			val = strings.TrimSpace(rest[:end])
			rest = rest[end:]
		}
		switch key {
		case "realm":
			c.realm = val
		case "nonce":
			c.nonce = val
		case "opaque":
			c.opaque = val
		case "algorithm":
			c.algorithm = strings.ToUpper(val)
		case "qop":
			for _, q := range strings.Split(val, ",") {
				if strings.TrimSpace(q) == "auth" {
					c.qopAuth = true
				}
			}
		}
	}
	if c.nonce == "" {
		return challenge{}, false
	}
	return c, true
}

// authorize builds the Authorization header answering a challenge for a GET of address. Only MD5 and
// SHA-256 (with or without -sess) and qop "auth" are supported; anything else is not answered.
func (c challenge) authorize(user, pass, address string) (string, bool) {
	var newHash func() hash.Hash
	alg := c.algorithm
	switch strings.TrimSuffix(alg, "-SESS") {
	case "", "MD5":
		newHash = md5.New
	case "SHA-256":
		newHash = sha256.New
	default:
		return "", false
	}
	sess := strings.HasSuffix(alg, "-SESS")
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	uri := u.RequestURI()
	sum := func(s string) string {
		h := newHash()
		h.Write([]byte(s))
		return hex.EncodeToString(h.Sum(nil))
	}
	cnonce := ""
	if c.qopAuth || sess {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		cnonce = hex.EncodeToString(b)
	}
	ha1 := sum(user + ":" + c.realm + ":" + pass)
	if sess {
		ha1 = sum(ha1 + ":" + c.nonce + ":" + cnonce)
	}
	ha2 := sum("GET:" + uri)
	const nc = "00000001"
	var response string
	if c.qopAuth {
		response = sum(ha1 + ":" + c.nonce + ":" + nc + ":" + cnonce + ":auth:" + ha2)
	} else {
		response = sum(ha1 + ":" + c.nonce + ":" + ha2)
	}
	q := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	out := fmt.Sprintf(`Digest username=%s, realm=%s, nonce=%s, uri=%s, response=%s`, q(user), q(c.realm), q(c.nonce), q(uri), q(response))
	if alg != "" {
		out += ", algorithm=" + alg
	}
	if c.qopAuth {
		out += `, qop=auth, nc=` + nc + `, cnonce=` + q(cnonce)
	}
	if c.opaque != "" {
		out += ", opaque=" + q(c.opaque)
	}
	return out, true
}
