package displays

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func pairedFx(t *testing.T) (*fx, string, string) {
	t.Helper()
	f, ctx := newFx(t)
	p, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: body()})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Fridge", Room: "Kitchen", ProfileID: p.ID, Viewer: DefaultViewer()})
	if err != nil {
		t.Fatal(err)
	}
	pr, err := f.c.StartPairing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Approve(ctx, f.jules, d.ID, pr.Code[:4]+" "+pr.Code[4:]); err != nil {
		t.Fatal(err)
	}
	tok, err := f.c.Claim(ctx, pr.ID, pr.Secret)
	if err != nil || !strings.HasPrefix(tok, "dsp_") {
		t.Fatalf("claim: %q %v", tok, err)
	}
	return f, d.ID, tok
}

func TestAScreenPairsWithACodeAndSeesOnlyWhatItMay(t *testing.T) {
	f, _, tok := pairedFx(t)
	ctx := t.Context()
	sc, err := f.c.Screen(ctx, tok)
	if err != nil || sc.Display.Name != "Fridge" || sc.Profile == nil {
		t.Fatalf("screen: %+v %v", sc, err)
	}
	for _, pg := range sc.Profile.Pages {
		for _, it := range pg.Items {
			if it.Tile == "board" || it.Tile == "feed" {
				t.Fatalf("a tile the screen may not show was sent: %s", it.Tile)
			}
		}
	}
	if len(sc.Profile.Pages[0].Items) != 1 {
		t.Fatalf("the clock should stay: %+v", sc.Profile.Pages[0].Items)
	}
}

func TestOnlyGroupAdminsApproveAndTheCodeWorksOnce(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Fridge", Viewer: DefaultViewer()})
	pr, _ := f.c.StartPairing(ctx)
	if err := f.c.Approve(ctx, f.robin, d.ID, pr.Code); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult without manage_area: %v", err)
	}
	if err := f.c.Approve(ctx, f.jules, d.ID, "00000000"); !errors.Is(err, ErrNoCode) {
		t.Fatalf("a wrong code: %v", err)
	}
	if _, err := f.c.Claim(ctx, pr.ID, pr.Secret); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("before approval: %v", err)
	}
	if err := f.c.Approve(ctx, f.jules, d.ID, pr.Code); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Approve(ctx, f.jules, d.ID, pr.Code); !errors.Is(err, ErrNoCode) {
		t.Fatalf("a code used twice: %v", err)
	}
	if _, err := f.c.Claim(ctx, pr.ID, "sec_wrong"); !errors.Is(err, ErrNoCode) {
		t.Fatalf("a wrong secret: %v", err)
	}
	if _, err := f.c.Claim(ctx, pr.ID, pr.Secret); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Claim(ctx, pr.ID, pr.Secret); !errors.Is(err, ErrNoCode) {
		t.Fatalf("the token is handed over once: %v", err)
	}
}

func TestACodeExpiresAfterFifteenMinutes(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Fridge", Viewer: DefaultViewer()})
	pr, _ := f.c.StartPairing(ctx)
	*f.now = f.now.Add(PairingLifetime + time.Second)
	if err := f.c.Approve(ctx, f.jules, d.ID, pr.Code); !errors.Is(err, ErrNoCode) {
		t.Fatalf("expired: %v", err)
	}
}

func TestUnpairingRetiringAndRepairingStopTheOldScreen(t *testing.T) {
	f, did, tok := pairedFx(t)
	ctx := t.Context()
	if err := f.c.Unpair(ctx, f.robin, did); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("robin: %v", err)
	}
	if err := f.c.Unpair(ctx, f.jules, did); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Screen(ctx, tok); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("after unpair: %v", err)
	}
	// Pair again, then pair a second screen: the first stops.
	pr, _ := f.c.StartPairing(ctx)
	_ = f.c.Approve(ctx, f.jules, did, pr.Code)
	t1, _ := f.c.Claim(ctx, pr.ID, pr.Secret)
	pr2, _ := f.c.StartPairing(ctx)
	_ = f.c.Approve(ctx, f.jules, did, pr2.Code)
	t2, _ := f.c.Claim(ctx, pr2.ID, pr2.Secret)
	if _, err := f.c.Screen(ctx, t1); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("the replaced screen: %v", err)
	}
	if _, err := f.c.Screen(ctx, t2); err != nil {
		t.Fatal(err)
	}
	if err := f.c.RetireDisplay(ctx, f.jules, did); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Screen(ctx, t2); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("a retired display: %v", err)
	}
	if _, err := f.c.Screen(ctx, "not-a-token"); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("junk: %v", err)
	}
}

func TestPairedStateShowsOnTheDisplay(t *testing.T) {
	f, did, _ := pairedFx(t)
	d, err := f.c.GetDisplay(t.Context(), f.jules, did)
	if err != nil || !d.Paired {
		t.Fatalf("paired: %+v %v", d, err)
	}
}

func TestPendingCodesAreBounded(t *testing.T) {
	f, ctx := newFx(t)
	for i := 0; i < MaxPending; i++ {
		if _, err := f.c.StartPairing(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.c.StartPairing(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("flooding: %v", err)
	}
}
