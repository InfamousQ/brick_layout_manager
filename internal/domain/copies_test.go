package domain

import "testing"

func TestValidateCopies(t *testing.T) {
	for n, ok := range map[int]bool{-1: false, 0: true, 1: true, 99: true, 100: false} {
		if got := len(ValidateCopies(n)) == 0; got != ok {
			t.Errorf("ValidateCopies(%d) ok = %v, want %v", n, got, ok)
		}
	}
	if SeesCopies(Viewer{}, "") || !SeesCopies(Viewer{UserID: "u1"}, "u1") || SeesCopies(Viewer{UserID: "u2"}, "u1") {
		t.Error("SeesCopies")
	}
}
