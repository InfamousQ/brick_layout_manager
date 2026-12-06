package domain

import "testing"

func TestValidateSignUp(t *testing.T) {
	ok := ValidateSignUp("anna@example.com", "Anna", "long enough pw")
	if len(ok) != 0 {
		t.Fatalf("valid input rejected: %v", ok)
	}
	bad := ValidateSignUp("not-an-email", "A", "short")
	for _, f := range []string{"email", "displayName", "password"} {
		if bad[f] == "" {
			t.Errorf("%s not rejected", f)
		}
	}
	for _, e := range []string{"Anna <anna@example.com>", "anna@localhost", "", "a@b@c.com"} {
		if ValidateSignUp(e, "Anna", "long enough pw")["email"] == "" {
			t.Errorf("email %q accepted", e)
		}
	}
}

func TestNormalize(t *testing.T) {
	if got := NormalizeEmail("  Anna@Example.COM "); got != "anna@example.com" {
		t.Errorf("email %q", got)
	}
	if got := NormalizeDisplayName("  Anna   the  Admin "); got != "Anna the Admin" {
		t.Errorf("name %q", got)
	}
}

func TestCheckURL(t *testing.T) {
	for _, s := range []string{"", "https://example.com", "http://example.com/a?b=c"} {
		if CheckURL(s) != "" {
			t.Errorf("%q rejected", s)
		}
	}
	for _, s := range []string{"javascript:alert(1)", "example.com", "ftp://example.com", "https://"} {
		if CheckURL(s) == "" {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestCanView(t *testing.T) {
	owner := Viewer{UserID: "u_owner"}
	other := Viewer{UserID: "u_other"}
	visitor := Viewer{}
	admin := Viewer{UserID: "u_admin", IsAdmin: true}

	tests := []struct {
		name             string
		v                Viewer
		ownerStatus, vis string
		want             bool
	}{
		{"public, visitor", visitor, "active", "public", true},
		{"public of blocked owner, visitor", visitor, "blocked", "public", false},
		{"public of blocked owner, admin", admin, "blocked", "public", true},
		{"hidden, owner", owner, "active", "hidden", true},
		{"hidden, other member", other, "active", "hidden", false},
		{"hidden, admin", admin, "active", "hidden", true},
		{"admin-hidden, owner", owner, "active", "admin-hidden", false},
		{"admin-hidden, admin", admin, "active", "admin-hidden", true},
	}
	for _, tc := range tests {
		if got := CanView(tc.v, "u_owner", tc.ownerStatus, tc.vis); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	if !ShowNotes(owner, "u_owner") || ShowNotes(other, "u_owner") || ShowNotes(visitor, "u_owner") || ShowNotes(admin, "u_owner") {
		t.Error("notes must go to the owner only")
	}
}

func TestNormalizeRoles(t *testing.T) {
	got, msg := NormalizeRoles([]string{"admin", "member", "admin"})
	if msg != "" || len(got) != 2 || got[0] != "member" || got[1] != "admin" {
		t.Errorf("got %v %q", got, msg)
	}
	if _, msg := NormalizeRoles([]string{"admin"}); msg == "" {
		t.Error("removing Member accepted")
	}
	if _, msg := NormalizeRoles([]string{"member", "owner"}); msg == "" {
		t.Error("unknown role accepted")
	}
}
