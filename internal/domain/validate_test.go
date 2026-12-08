package domain

import (
	"strings"
	"testing"
)

func TestValidateSignUp(t *testing.T) {
	ok := ValidateSignUp("anna@example.com", "Anna", "long enough pw")
	if len(ok) != 0 {
		t.Fatalf("valid input rejected: %v", ok)
	}
	bad := ValidateSignUp("not-an-email", "A", "short")
	for _, f := range []string{"email", "displayName", "password"} {
		if bad[f].Code == "" || bad[f].Message == "" {
			t.Errorf("%s not rejected", f)
		}
	}
	for _, e := range []string{"Anna <anna@example.com>", "anna@localhost", "", "a@b@c.com"} {
		if ValidateSignUp(e, "Anna", "long enough pw")["email"].Code == "" {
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
		if CheckURL(s) != nil {
			t.Errorf("%q rejected", s)
		}
	}
	for _, s := range []string{"javascript:alert(1)", "example.com", "ftp://example.com", "https://"} {
		if CheckURL(s) == nil {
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
	got, ferr := NormalizeRoles([]string{"admin", "member", "admin"})
	if ferr != nil || len(got) != 2 || got[0] != "member" || got[1] != "admin" {
		t.Errorf("got %v %v", got, ferr)
	}
	if _, ferr := NormalizeRoles([]string{"admin"}); ferr == nil || ferr.Code != "member_role_required" {
		t.Errorf("removing Member: %v", ferr)
	}
	if _, ferr := NormalizeRoles([]string{"member", "owner"}); ferr == nil || ferr.Code != "role_unknown" {
		t.Errorf("unknown role: %v", ferr)
	}
}

// The frontend words an error from its code and params (tech/03), so they
// must be there.
func TestFieldErrorCodes(t *testing.T) {
	errs := ValidateSignUp("", "A", "short")
	want := map[string]string{"email": "email_missing", "displayName": "length_between", "password": "too_short"}
	for f, code := range want {
		if errs[f].Code != code {
			t.Errorf("%s: code %q, want %q", f, errs[f].Code, code)
		}
	}
	if p := errs["displayName"].Params; p["min"] != DisplayNameMin || p["max"] != DisplayNameMax {
		t.Errorf("display name params %v", p)
	}
	if p := errs["password"].Params; p["min"] != PasswordMin {
		t.Errorf("password params %v", p)
	}
	if e := ValidateProfile("Anna", strings.Repeat("b", BioMax+1), "")["bio"]; e.Code != "too_long" || e.Params["max"] != BioMax {
		t.Errorf("bio: %+v", e)
	}
}

func TestLanguages(t *testing.T) {
	for _, l := range []string{"en", "fi", "sv"} {
		if !IsLanguage(l) {
			t.Errorf("%s refused", l)
		}
	}
	for _, l := range []string{"", "de", "EN", "fi-FI"} {
		if IsLanguage(l) {
			t.Errorf("%q accepted", l)
		}
	}
}
