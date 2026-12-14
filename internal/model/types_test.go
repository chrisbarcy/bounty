package model

import (
	"reflect"
	"testing"
	"time"
)

func TestRewardFormula(t *testing.T) {
	cfg := DefaultSettings()

	if got := RewardSeconds(30, DifficultyEasy, cfg); got != 15*60 {
		t.Fatalf("easy 30m: got %d sec, want %d", got, 15*60)
	}
	if got := RewardSeconds(30, DifficultyMedium, cfg); got != 30*60 {
		t.Fatalf("medium 30m: got %d sec, want %d", got, 30*60)
	}
	if got := RewardSeconds(30, DifficultyHard, cfg); got != 45*60 {
		t.Fatalf("hard 30m: got %d sec, want %d", got, 45*60)
	}

	// Fractional minutes: 1.0 * 0.5 * 15 = 7.5m = 450s
	if got := RewardSeconds(15, DifficultyEasy, cfg); got != 450 {
		t.Fatalf("easy 15m: got %d sec, want 450", got)
	}

	// Custom base constant
	cfg.BaseConstant = 2.0
	if got := RewardSeconds(20, DifficultyHard, cfg); got != 60*60 {
		t.Fatalf("custom base hard 20m: got %d sec, want 3600", got)
	}
}

func TestParseTags(t *testing.T) {
	got := ParseTags(" Work, #coding, go, work, , #Go ")
	want := []string{"work", "coding", "go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseTags got %v, want %v", got, want)
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := FormatDuration(3665); got != "01:01:05" {
		t.Fatalf("FormatDuration(3665) = %q, want 01:01:05", got)
	}
	if got := FormatDuration(125); got != "02:05" {
		t.Fatalf("FormatDuration(125) = %q, want 02:05", got)
	}
	if got := FormatRewardCompact(450); got != "7m 30s" {
		t.Fatalf("FormatRewardCompact(450) = %q, want 7m 30s", got)
	}
	if got := FormatRewardCompact(5400); got != "1h 30m" {
		t.Fatalf("FormatRewardCompact(5400) = %q, want 1h 30m", got)
	}
}

func TestDueDates(t *testing.T) {
	loc := time.FixedZone("PST", -8*3600)
	now := time.Date(2026, 12, 5, 16, 0, 0, 0, loc)

	overdue := Task{DueDate: "2026-12-04"}
	if !overdue.IsOverdue(now) || overdue.IsDueToday(now) {
		t.Fatalf("expected 2026-12-04 to be overdue")
	}

	today := Task{DueDate: "2026-12-05"}
	if today.IsOverdue(now) || !today.IsDueToday(now) {
		t.Fatalf("expected 2026-12-05 to be due today")
	}

	future := Task{DueDate: "2026-12-06"}
	if future.IsOverdue(now) || future.IsDueToday(now) {
		t.Fatalf("expected 2026-12-06 to be neither overdue nor today")
	}
}
