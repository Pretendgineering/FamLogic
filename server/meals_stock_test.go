package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMealBookStock(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "meals": true}, "setupDone": true})
	// A fake Open Food Facts.
	off := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":1,"product":{"product_name":"Oat milk","brands":"Oatly, Sweden","nutriscore_grade":"b","nova_group":3,"nutriments":{"energy-kcal_100g":46,"sugars_100g":4},"categories_tags":["en:beverages"]}}`))
	}))
	defer off.Close()
	old := offURL
	offURL = off.URL + "/"
	defer func() { offURL = old }()
	st, look := e.status("GET", "/api/pantry/lookup?barcode=7394376616501", f.mom, nil)
	if st != 200 || look["name"] != "Oat milk" || look["brand"] != "Oatly" || look["category"] != "Drinks" {
		t.Fatalf("lookup: %d %v", st, look)
	}
	add := map[string]any{"name": "Oat milk", "barcode": "7394376616501", "category": "Drinks", "cost": 1.85, "store": "Corner shop", "health": look["health"]}
	if st, out := e.status("POST", "/api/pantry", f.mom, add); st != 200 || out["qty"] != 1.0 {
		t.Fatalf("add: %d %v", st, out)
	}
	add["cost"] = 1.95
	st, out := e.status("POST", "/api/pantry", f.mom, add) // bought again: topped up, a second price
	if st != 200 || out["qty"] != 2.0 || len(out["prices"].([]any)) != 2 {
		t.Fatalf("again: %d %v", st, out)
	}
	if st, _ := e.status("POST", "/api/pantry", f.kid, map[string]any{"name": "Sweets"}); st != 403 && st != 200 {
		t.Fatalf("younger child: %d", st)
	}
	_, all := e.status("GET", "/api/pantry", f.teen, nil)
	if n := len(all["items"].([]any)); n < 1 {
		t.Fatalf("list: %v", all)
	}
	id := out["id"].(string)
	if st, _ := e.status("DELETE", "/api/pantry/"+id, f.mom, nil); st != 204 {
		t.Fatalf("delete: %d", st)
	}
	// The wrap-up time.
	if st, _ := e.status("PUT", "/api/wrapup", f.mom, map[string]any{"time": "20:30"}); st != 200 {
		t.Fatalf("wrapup: %d", st)
	}
	if st, _ := e.status("PUT", "/api/wrapup", f.kid, map[string]any{"time": "20:30"}); st != 403 {
		t.Fatalf("child sets wrapup: %d", st)
	}
}
