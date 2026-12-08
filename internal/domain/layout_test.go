package domain

import "testing"

func TestFootprint(t *testing.T) {
	for rot, want := range map[int][2]int{0: {32, 16}, 90: {16, 32}, 180: {32, 16}, 270: {16, 32}} {
		if w, h := Footprint(32, 16, rot); w != want[0] || h != want[1] {
			t.Errorf("rotation %d: %d × %d, want %v", rot, w, h, want)
		}
	}
}

func TestValidateLayout(t *testing.T) {
	ok := LayoutItem{Kind: "module", Ref: "m_1", X: 1, Y: 1, Rotation: 270}
	if errs := ValidateLayout("Club", 100, 50, "", []LayoutItem{ok}); len(errs) != 0 {
		t.Errorf("valid layout: %v", errs)
	}
	if errs := ValidateLayout("Club", 4001, 0, "", nil); errs["width"].Code != "number_between" || errs["height"].Code != "number_between" {
		t.Errorf("size: %v", errs)
	}
	cases := map[string]LayoutItem{
		"item_invalid": {Kind: "plate", Ref: "m_1", X: 1, Y: 1},
		"item_outside": {Kind: "layout", Ref: "l_1", X: 101, Y: 1},
	}
	for code, it := range cases {
		errs := ValidateLayout("Club", 100, 50, "", []LayoutItem{ok, it})
		if errs["items"].Code != code || errs["items"].Params["item"] != 2 {
			t.Errorf("%s: %v", code, errs)
		}
	}
	if errs := ValidateLayout("Club", 10, 10, "", []LayoutItem{{Kind: "module", Ref: "m_1", X: 1, Y: 1, Rotation: 45}}); errs["items"].Code != "item_invalid" {
		t.Errorf("rotation 45: %v", errs)
	}
	if errs := ValidateLayout("Club", 10, 10, "", make([]LayoutItem, MaxLayoutItems+1)); errs["items"].Code != "too_many_items" {
		t.Errorf("too many: %v", errs)
	}
}

func TestCanUse(t *testing.T) {
	me := Viewer{UserID: "u_me"}
	for _, c := range []struct {
		owner, status, visibility string
		want                      bool
	}{
		{"u_me", "active", "hidden", true},
		{"u_me", "active", "admin-hidden", false},
		{"u_other", "active", "public", true},
		{"u_other", "blocked", "public", false},
		{"u_other", "active", "hidden", false},
	} {
		if got := CanUse(me, c.owner, c.status, c.visibility); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	if CanUse(Viewer{}, "u_other", "active", "public") {
		t.Error("a visitor can't place anything")
	}
}
