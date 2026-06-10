package workflow

import (
	"testing"
	"time"
)

func TestCronMatches(t *testing.T) {
	tm := time.Date(2026, 6, 11, 9, 15, 0, 0, time.UTC) // Thursday
	tests := []struct {
		expr string
		want bool
	}{
		{"15 9 * * *", true},
		{"*/5 9 * * *", true},
		{"0,15,30 9 * * *", true},
		{"10-20 8-10 * * 4", true},
		{"16 9 * * *", false},
		{"15 10 * * *", false},
		{"15 9 * * 5", false},
	}
	for _, tt := range tests {
		got, err := CronMatches(tt.expr, tm)
		if err != nil {
			t.Fatalf("CronMatches(%q) unexpected error: %v", tt.expr, err)
		}
		if got != tt.want {
			t.Fatalf("CronMatches(%q)=%v want %v", tt.expr, got, tt.want)
		}
	}
}

func TestCronMatchesRejectsInvalid(t *testing.T) {
	if _, err := CronMatches("bad", time.Now()); err == nil {
		t.Fatal("expected invalid field count error")
	}
	if _, err := CronMatches("61 * * * *", time.Now()); err == nil {
		t.Fatal("expected bounds error")
	}
}
