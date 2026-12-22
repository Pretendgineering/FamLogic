package calendar

import (
	"errors"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func TestAFeedReadsAsItsMemberAtFetchTimeAndStopsWhenRevokedOrTheyLeave(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	fam := f.cal(t, f.jules, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c2")
	if _, err := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Therapy", "2026-12-28T10:00:00", "", "UTC", "", "e1")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.CreateEvent(ctx, f.jules, ev(fam.ID, "Pizza", "2026-12-28T18:00:00", "", "UTC", "", "e2")); err != nil {
		t.Fatal(err)
	}
	feed, token, err := f.c.CreateFeed(ctx, f.robin, "Phone", "")
	if err != nil || !strings.HasPrefix(token, FeedPrefix) || feed.Name != "Phone" {
		t.Fatalf("%+v %q %v", feed, token, err)
	}
	out, err := f.c.FeedICS(ctx, token)
	if err != nil || !strings.Contains(out, "SUMMARY:Therapy") || !strings.Contains(out, "SUMMARY:Pizza") {
		t.Fatalf("robin reads both: %v\n%s", err, out)
	}
	// Jules's feed never carries Robin's private event.
	_, jt, _ := f.c.CreateFeed(ctx, f.jules, "TV", "")
	jo, _ := f.c.FeedICS(ctx, jt)
	if strings.Contains(jo, "Therapy") || !strings.Contains(jo, "Pizza") {
		t.Fatalf("jules's feed:\n%s", jo)
	}
	// A feed of one calendar carries only it, and its name.
	_, ot, _ := f.c.CreateFeed(ctx, f.robin, "Family only", fam.ID)
	oo, _ := f.c.FeedICS(ctx, ot)
	if strings.Contains(oo, "Therapy") || !strings.Contains(oo, "X-WR-CALNAME:Family") {
		t.Fatalf("scoped feed:\n%s", oo)
	}
	// Someone cannot make a feed of a calendar they cannot read.
	if _, _, err := f.c.CreateFeed(ctx, f.jules, "x", mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	// Only a hash is kept.
	var n int
	_ = f.c.DB.QueryRow(`SELECT COUNT(*) FROM calendar_feeds WHERE token_hash = ?`, token).Scan(&n)
	if n != 0 {
		t.Fatal("the secret itself was stored")
	}
	// Garbage and a revoked feed look the same.
	for _, bad := range []string{"", "cf_", "cf_nope", strings.Repeat("x", 200)} {
		if _, err := f.c.FeedICS(ctx, bad); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	if err := f.c.RevokeFeed(ctx, f.jules, feed.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked someone else's: %v", err)
	}
	if err := f.c.RevokeFeed(ctx, f.robin, feed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.FeedICS(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked: %v", err)
	}
	// Leaving the group ends the others.
	if _, err := f.c.DB.Exec(`UPDATE memberships SET removed_at = ? WHERE id = ?`, f.now.Format("2006-01-02T15:04:05Z"), f.robinMem); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.FeedICS(ctx, ot); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed member's feed still answers: %v", err)
	}
}

func TestFeedLimit(t *testing.T) {
	f, ctx := newFx(t)
	for i := 0; i < MaxFeeds; i++ {
		if _, _, err := f.c.CreateFeed(ctx, f.robin, "f", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := f.c.CreateFeed(ctx, f.robin, "one too many", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	list, _ := f.c.Feeds(ctx, f.robin)
	if len(list) != MaxFeeds {
		t.Fatalf("%d", len(list))
	}
}
