package model

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Difficulty represents how challenging a task is and determines its reward multiplier.
type Difficulty string

const (
	DifficultyEasy   Difficulty = "easy"
	DifficultyMedium Difficulty = "medium"
	DifficultyHard   Difficulty = "hard"
)

// AllDifficulties lists difficulties in ascending order.
var AllDifficulties = []Difficulty{
	DifficultyEasy,
	DifficultyMedium,
	DifficultyHard,
}

// Label returns a human-readable uppercase label.
func (d Difficulty) Label() string {
	switch d {
	case DifficultyEasy:
		return "EASY"
	case DifficultyMedium:
		return "MEDIUM"
	case DifficultyHard:
		return "HARD"
	default:
		return strings.ToUpper(string(d))
	}
}

// Rank returns a sortable numeric rank.
func (d Difficulty) Rank() int {
	switch d {
	case DifficultyEasy:
		return 1
	case DifficultyMedium:
		return 2
	case DifficultyHard:
		return 3
	default:
		return 0
	}
}

// ParseDifficulty normalizes user input into a Difficulty.
func ParseDifficulty(s string) Difficulty {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "easy", "e":
		return DifficultyEasy
	case "hard", "h":
		return DifficultyHard
	default:
		return DifficultyMedium
	}
}

// Priority represents task urgency.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// AllPriorities lists priorities from lowest to highest.
var AllPriorities = []Priority{
	PriorityLow,
	PriorityMedium,
	PriorityHigh,
	PriorityUrgent,
}

// Label returns a concise display label.
func (p Priority) Label() string {
	switch p {
	case PriorityLow:
		return "LOW"
	case PriorityMedium:
		return "MED"
	case PriorityHigh:
		return "HIGH"
	case PriorityUrgent:
		return "URGENT"
	default:
		return "MED"
	}
}

// Rank returns a sortable numeric rank (higher = more urgent).
func (p Priority) Rank() int {
	switch p {
	case PriorityLow:
		return 1
	case PriorityMedium:
		return 2
	case PriorityHigh:
		return 3
	case PriorityUrgent:
		return 4
	default:
		return 2
	}
}

// ParsePriority normalizes user input into a Priority.
func ParsePriority(s string) Priority {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low", "l":
		return PriorityLow
	case "high", "h":
		return PriorityHigh
	case "urgent", "u":
		return PriorityUrgent
	default:
		return PriorityMedium
	}
}

// Coding theme identifiers supported by the TUI when UseTerminalColors is false.
const (
	ThemeNord       = "nord"
	ThemeGruvbox    = "gruvbox"
	ThemeTokyoNight = "tokyo-night"
	ThemeAyuDark    = "ayu-dark"
	ThemeRosePine   = "rose-pine"
	ThemeEverforest = "everforest"
	ThemeCatppuccin = "catppuccin"
	ThemeDracula    = "dracula"
)

// AllThemes lists selectable coding themes in display order.
var AllThemes = []string{
	ThemeNord,
	ThemeGruvbox,
	ThemeTokyoNight,
	ThemeAyuDark,
	ThemeRosePine,
	ThemeEverforest,
	ThemeCatppuccin,
	ThemeDracula,
}

// ThemeLabel returns a human-readable display name for a theme ID.
func ThemeLabel(theme string) string {
	switch NormalizeTheme(theme) {
	case ThemeNord:
		return "Nord"
	case ThemeGruvbox:
		return "Gruvbox"
	case ThemeTokyoNight:
		return "Tokyo Night"
	case ThemeAyuDark:
		return "Ayu Dark"
	case ThemeRosePine:
		return "Rosé Pine"
	case ThemeEverforest:
		return "Everforest"
	case ThemeCatppuccin:
		return "Catppuccin"
	case ThemeDracula:
		return "Dracula"
	default:
		return "Nord"
	}
}

// NormalizeTheme maps unknown theme IDs to the default Nord coding theme.
func NormalizeTheme(theme string) string {
	switch strings.ToLower(strings.TrimSpace(theme)) {
	case ThemeNord, ThemeGruvbox, ThemeTokyoNight, ThemeAyuDark, ThemeRosePine, ThemeEverforest, ThemeCatppuccin, ThemeDracula:
		return strings.ToLower(strings.TrimSpace(theme))
	default:
		return ThemeNord
	}
}

// Settings holds configurable reward multipliers, UI color mode/theme, and notification preferences.
type Settings struct {
	BaseConstant      float64
	EasyMultiplier    float64
	MediumMultiplier  float64
	HardMultiplier    float64
	TerminalBell      bool
	DesktopNotify     bool
	UseTerminalColors bool
	Theme             string
}

// DefaultSettings returns the standard out-of-the-box reward formula settings.
func DefaultSettings() Settings {
	return Settings{
		BaseConstant:      1.0,
		EasyMultiplier:    0.5,
		MediumMultiplier:  1.0,
		HardMultiplier:    1.5,
		TerminalBell:      true,
		DesktopNotify:     true,
		UseTerminalColors: true,
		Theme:             ThemeNord,
	}
}

// Multiplier returns the configured multiplier for a given difficulty.
func (s Settings) Multiplier(d Difficulty) float64 {
	switch d {
	case DifficultyEasy:
		return s.EasyMultiplier
	case DifficultyMedium:
		return s.MediumMultiplier
	case DifficultyHard:
		return s.HardMultiplier
	default:
		return s.MediumMultiplier
	}
}

// Task represents a bounty on the board.
type Task struct {
	ID               int64
	Title            string
	Notes            string
	Tags             []string
	EstimatedMinutes int
	Difficulty       Difficulty
	Priority         Priority
	DueDate          string // Optional YYYY-MM-DD
	Repeatable       bool
	Completed        bool
	CompletedCount   int
	LastCompletedAt  *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// RewardMinutes calculates the reward in minutes: base_constant * difficulty_multiplier * estimated_minutes.
func RewardMinutes(estimatedMinutes int, d Difficulty, s Settings) float64 {
	if estimatedMinutes <= 0 {
		return 0
	}
	return s.BaseConstant * s.Multiplier(d) * float64(estimatedMinutes)
}

// RewardSeconds calculates the rounded integer reward in seconds.
func RewardSeconds(estimatedMinutes int, d Difficulty, s Settings) int {
	mins := RewardMinutes(estimatedMinutes, d, s)
	if mins <= 0 {
		return 0
	}
	return int(math.Round(mins * 60))
}

// Bank tracks available and historical reward time in seconds.
type Bank struct {
	BankedSeconds      int
	TotalEarnedSeconds int
	TotalSpentSeconds  int
}

// CompletionEntry records each completed bounty and the reward earned.
type CompletionEntry struct {
	ID               int64
	TaskID           int64
	TaskTitle        string
	Difficulty       Difficulty
	EstimatedMinutes int
	RewardSeconds    int
	CompletedAt      time.Time
}

// ParseTags splits a comma-separated tag string into trimmed, deduplicated lowercase tags.
func ParseTags(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(p), "#"))
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if _, exists := seen[lower]; exists {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, lower)
	}
	return out
}

// FormatDuration formats seconds as HH:MM:SS or MM:SS for timer display.
func FormatDuration(totalSeconds int) string {
	if totalSeconds < 0 {
		totalSeconds = 0
	}
	h := totalSeconds / 3600
	m := (totalSeconds % 3600) / 60
	s := totalSeconds % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// FormatRewardCompact formats seconds cleanly for task rows (e.g. "45m", "1h 15m", "22m 30s").
func FormatRewardCompact(totalSeconds int) string {
	if totalSeconds <= 0 {
		return "0m"
	}
	h := totalSeconds / 3600
	m := (totalSeconds % 3600) / 60
	s := totalSeconds % 60
	switch {
	case h > 0 && m > 0 && s > 0:
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case h > 0 && s > 0:
		return fmt.Sprintf("%dh %ds", h, s)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	case m > 0 && s > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

// IsOverdue returns true if DueDate is set (YYYY-MM-DD) and strictly before today's local date.
func (t Task) IsOverdue(now time.Time) bool {
	if t.DueDate == "" || t.Completed {
		return false
	}
	due, err := time.ParseInLocation("2006-01-02", t.DueDate, now.Location())
	if err != nil {
		return false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return due.Before(today)
}

// IsDueToday returns true if DueDate matches today's local date.
func (t Task) IsDueToday(now time.Time) bool {
	if t.DueDate == "" || t.Completed {
		return false
	}
	return t.DueDate == now.Format("2006-01-02")
}
