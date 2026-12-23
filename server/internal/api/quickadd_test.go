package api

import (
	"encoding/json"
	"testing"
)

func TestQuickAddPreviewAPI(t *testing.T) {
	fx := newCalFx(t)
	g := fx.g + "/quickadd/preview"
	var pv QuickAddPreview
	rec := do(fx.h, "POST", g, fx.rt.Token, map[string]any{"text": "water plants every monday for Jules", "zone": "America/Chicago"})
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || pv.Title != "Water plants" || pv.Repeat == nil || *pv.Repeat != "FREQ=WEEKLY;BYDAY=MO" || pv.People == nil || len(*pv.People) != 1 || !pv.Ready {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if (*pv.People)[0] != fx.mem["Jules"] {
		t.Fatalf("named the wrong person: %v", *pv.People)
	}
	// An unknown person is a question, never everyone.
	rec = do(fx.h, "POST", g, fx.rt.Token, map[string]any{"text": "clean room for Zed"})
	pv = QuickAddPreview{}
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if pv.Ready || pv.People != nil || pv.Questions == nil {
		t.Fatalf("%s", rec.Body.String())
	}
	for _, c := range []struct {
		body map[string]any
		tok  string
		want int
	}{
		{map[string]any{"text": ""}, fx.rt.Token, 400},
		{map[string]any{"text": "x", "zone": "Nowhere/Land"}, fx.rt.Token, 400},
		{map[string]any{"text": "buy milk"}, "", 401},
	} {
		if rec := do(fx.h, "POST", g, c.tok, c.body); rec.Code != c.want {
			t.Fatalf("%v: %d", c.body, rec.Code)
		}
	}
	if rec := do(fx.h, "POST", "/v1/groups/nosuch/quickadd/preview", fx.rt.Token, map[string]any{"text": "x"}); rec.Code != 404 {
		t.Fatalf("not a member: %d", rec.Code)
	}
}
