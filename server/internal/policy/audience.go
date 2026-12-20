package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Audience kinds (spec 03C, the record envelope in 12.5).
const (
	AudiencePrivate   = "private"
	AudienceEveryone  = "everyone"
	AudienceSelected  = "selected"
	AudienceSelectAll = "select_all"
)

// Audience says who may be eligible to read an item. It is never a grant of
// module permissions: Decide and the sharing rules still apply on top.
type Audience struct {
	Kind string
	IDs  []string // membership ids, for selected and select_all
}

// ResolutionError means the audience needs a deliberate choice before it can
// be used (AUD-02). Nothing is widened to Everyone, shared or notified.
type ResolutionError struct{ Reason string }

func (e *ResolutionError) Error() string { return "choose who this is for: " + e.Reason }

// ErrStaleConfirmation means the audience or assignment changed after the
// person confirmed a preview (AUD-03).
var ErrStaleConfirmation = errors.New("this changed since you confirmed it; review it again")

// SelectAll selects the currently eligible members one by one. Later joiners
// are not added (03C).
func SelectAll(eligible []string) Audience {
	return Audience{Kind: AudienceSelectAll, IDs: sortedUnique(eligible)}
}

// Validate checks an audience against the members who exist, refusing the
// cases AUD-02 lists: nobody selected, a name that matches no member, or the
// same person twice. known maps membership id to whether it is eligible.
func (a Audience) Validate(known map[string]bool) error {
	switch a.Kind {
	case AudiencePrivate, AudienceEveryone:
		return nil
	case AudienceSelected, AudienceSelectAll:
		if len(a.IDs) == 0 {
			return &ResolutionError{"nobody is selected"}
		}
		seen := map[string]bool{}
		for _, id := range a.IDs {
			if !known[id] {
				return &ResolutionError{fmt.Sprintf("%q is not an eligible member", id)}
			}
			if seen[id] {
				return &ResolutionError{fmt.Sprintf("%q is selected twice", id)}
			}
			seen[id] = true
		}
		return nil
	}
	return &ResolutionError{"unknown audience " + a.Kind}
}

// Resolve returns who is eligible to read right now. Leaving the group ends
// access through every kind of audience, because only currently eligible
// members are ever returned.
func (a Audience) Resolve(owner string, eligible []string) []string {
	now := map[string]bool{}
	for _, id := range eligible {
		now[id] = true
	}
	var out []string
	switch a.Kind {
	case AudiencePrivate:
		if now[owner] {
			out = []string{owner}
		}
	case AudienceEveryone:
		out = append(out, eligible...)
	case AudienceSelected, AudienceSelectAll:
		for _, id := range a.IDs {
			if now[id] {
				out = append(out, id)
			}
		}
	}
	return sortedUnique(out)
}

// Confirmation is the token a client sends back to commit what it previewed.
// It covers the audience and the assignees as they were when previewed.
func Confirmation(a Audience, assignees []string) string {
	h := sha256.Sum256([]byte(a.Kind + "|" + strings.Join(sortedUnique(a.IDs), ",") + "|" + strings.Join(sortedUnique(assignees), ",")))
	return hex.EncodeToString(h[:])
}

// CheckConfirmation rejects a stale confirmation: the current state must hash
// to the token the person confirmed.
func CheckConfirmation(token string, current Audience, assignees []string) error {
	if token != Confirmation(current, assignees) {
		return ErrStaleConfirmation
	}
	return nil
}

func sortedUnique(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
