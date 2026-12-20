package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"sync"
	"time"
)

// setupGuard checks the setup password. Until setup is done, anyone who can
// reach the server could claim it; the password, set by whoever runs the
// server, stops that. It is compared in constant time, never logged, and
// wrong guesses are throttled.
type setupGuard struct {
	hash [sha256.Size]byte
	on   bool

	mu       sync.Mutex
	failures []time.Time
	now      func() time.Time
}

type setupVerdict int

const (
	setupOK setupVerdict = iota
	setupOff
	setupWrong
	setupTooMany
)

const (
	setupMaxFailures = 5
	setupWindow      = time.Minute
)

func newSetupGuard(password string) *setupGuard {
	g := &setupGuard{now: time.Now}
	if password != "" {
		g.hash = sha256.Sum256([]byte(password))
		g.on = true
	}
	return g
}

func (g *setupGuard) enabled() bool { return g.on }

func (g *setupGuard) check(given string) setupVerdict {
	if !g.on {
		return setupOff
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	cutoff := g.now().Add(-setupWindow)
	kept := g.failures[:0]
	for _, t := range g.failures {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	g.failures = kept
	if len(g.failures) >= setupMaxFailures {
		return setupTooMany
	}
	// Hash first so the comparison does not depend on the length typed.
	h := sha256.Sum256([]byte(given))
	if subtle.ConstantTimeCompare(h[:], g.hash[:]) == 1 {
		return setupOK
	}
	g.failures = append(g.failures, g.now())
	return setupWrong
}
