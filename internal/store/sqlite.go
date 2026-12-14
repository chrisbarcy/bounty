package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/chris/bounty-board/internal/model"
	_ "modernc.org/sqlite"
)

// Store persists bounty board tasks, banked reward time, settings, and completion logs in SQLite.
type Store struct {
	db   *sql.DB
	path string
}

// DefaultDBPath resolves the local XDG data path (~/.local/share/bounty-board/bounty.db).
func DefaultDBPath() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "bounty-board", "bounty.db"), nil
}

// Open opens (or creates) the SQLite database at dbPath and runs schema initialization.
func Open(dbPath string) (*Store, error) {
	if dbPath == "" {
		var err error
		dbPath, err = DefaultDBPath()
		if err != nil {
			return nil, err
		}
	}
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}
	// SQLite works best with a single writer connection in a single-process CLI.
	db.SetMaxOpenConns(1)

	s := &Store{db: db, path: dbPath}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Path returns the filesystem path of the SQLite database.
func (s *Store) Path() string {
	return s.path
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) initSchema() error {
	const ddl = `
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS tasks (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	title             TEXT    NOT NULL,
	notes             TEXT    NOT NULL DEFAULT '',
	tags_json         TEXT    NOT NULL DEFAULT '[]',
	estimated_minutes INTEGER NOT NULL,
	difficulty        TEXT    NOT NULL,
	priority          TEXT    NOT NULL DEFAULT 'medium',
	due_date          TEXT    NOT NULL DEFAULT '',
	repeatable        INTEGER NOT NULL DEFAULT 0,
	completed         INTEGER NOT NULL DEFAULT 0,
	completed_count   INTEGER NOT NULL DEFAULT 0,
	last_completed_at TEXT    NULL,
	created_at        TEXT    NOT NULL,
	updated_at        TEXT    NOT NULL
);

CREATE TABLE IF NOT EXISTS bank (
	id                   INTEGER PRIMARY KEY CHECK (id = 1),
	banked_seconds       INTEGER NOT NULL DEFAULT 0,
	total_earned_seconds INTEGER NOT NULL DEFAULT 0,
	total_spent_seconds  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS settings (
	id                  INTEGER PRIMARY KEY CHECK (id = 1),
	base_constant       REAL    NOT NULL DEFAULT 1.0,
	easy_mult           REAL    NOT NULL DEFAULT 0.5,
	medium_mult         REAL    NOT NULL DEFAULT 1.0,
	hard_mult           REAL    NOT NULL DEFAULT 1.5,
	terminal_bell       INTEGER NOT NULL DEFAULT 1,
	desktop_notify      INTEGER NOT NULL DEFAULT 1,
	last_task_title     TEXT    NOT NULL DEFAULT '',
	last_task_minutes   INTEGER NOT NULL DEFAULT 30,
	use_terminal_colors INTEGER NOT NULL DEFAULT 1,
	theme               TEXT    NOT NULL DEFAULT 'nord'
);

CREATE TABLE IF NOT EXISTS completions (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id           INTEGER NOT NULL,
	task_title        TEXT    NOT NULL,
	difficulty        TEXT    NOT NULL,
	estimated_minutes INTEGER NOT NULL,
	reward_seconds    INTEGER NOT NULL,
	completed_at      TEXT    NOT NULL
);
`
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}

	if _, err := s.db.Exec(`INSERT OR IGNORE INTO bank (id, banked_seconds, total_earned_seconds, total_spent_seconds) VALUES (1, 0, 0, 0)`); err != nil {
		return fmt.Errorf("seed bank: %w", err)
	}
	def := model.DefaultSettings()
	if _, err := s.db.Exec(
		`INSERT OR IGNORE INTO settings (id, base_constant, easy_mult, medium_mult, hard_mult, terminal_bell, desktop_notify) VALUES (1, ?, ?, ?, ?, ?, ?)`,
		def.BaseConstant, def.EasyMultiplier, def.MediumMultiplier, def.HardMultiplier, boolToInt(def.TerminalBell), boolToInt(def.DesktopNotify),
	); err != nil {
		return fmt.Errorf("seed settings: %w", err)
	}
	if err := s.ensureColumn("settings", "last_task_title", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate settings.last_task_title: %w", err)
	}
	if err := s.ensureColumn("settings", "last_task_minutes", "INTEGER NOT NULL DEFAULT 30"); err != nil {
		return fmt.Errorf("migrate settings.last_task_minutes: %w", err)
	}
	if err := s.ensureColumn("settings", "use_terminal_colors", "INTEGER NOT NULL DEFAULT 1"); err != nil {
		return fmt.Errorf("migrate settings.use_terminal_colors: %w", err)
	}
	if err := s.ensureColumn("settings", "theme", "TEXT NOT NULL DEFAULT 'nord'"); err != nil {
		return fmt.Errorf("migrate settings.theme: %w", err)
	}
	return nil
}

func (s *Store) ensureColumn(table, column, definition string) error {
	rows, err := s.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, definition))
	return err
}

// CreateTask inserts a new bounty task and returns it with its assigned ID.
func (s *Store) CreateTask(t model.Task) (model.Task, error) {
	now := time.Now().UTC()
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	if t.Difficulty == "" {
		t.Difficulty = model.DifficultyMedium
	}
	if t.Priority == "" {
		t.Priority = model.PriorityMedium
	}

	tagsJSON, err := json.Marshal(t.Tags)
	if err != nil {
		return t, fmt.Errorf("marshal tags: %w", err)
	}

	res, err := s.db.Exec(
		`INSERT INTO tasks (title, notes, tags_json, estimated_minutes, difficulty, priority, due_date, repeatable, completed, completed_count, last_completed_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Title, t.Notes, string(tagsJSON), t.EstimatedMinutes, string(t.Difficulty), string(t.Priority),
		t.DueDate, boolToInt(t.Repeatable), boolToInt(t.Completed), t.CompletedCount, formatNullableTime(t.LastCompletedAt),
		t.CreatedAt.Format(time.RFC3339Nano), t.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return t, fmt.Errorf("insert task: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return t, fmt.Errorf("last insert id: %w", err)
	}
	t.ID = id
	_, _ = s.db.Exec(`UPDATE settings SET last_task_title = ?, last_task_minutes = ? WHERE id = 1`, t.Title, t.EstimatedMinutes)
	return t, nil
}

// UpdateTask updates an existing task's editable fields.
func (s *Store) UpdateTask(t model.Task) (model.Task, error) {
	t.UpdatedAt = time.Now().UTC()
	tagsJSON, err := json.Marshal(t.Tags)
	if err != nil {
		return t, fmt.Errorf("marshal tags: %w", err)
	}
	res, err := s.db.Exec(
		`UPDATE tasks
		 SET title = ?, notes = ?, tags_json = ?, estimated_minutes = ?, difficulty = ?, priority = ?, due_date = ?, repeatable = ?, updated_at = ?
		 WHERE id = ?`,
		t.Title, t.Notes, string(tagsJSON), t.EstimatedMinutes, string(t.Difficulty), string(t.Priority),
		t.DueDate, boolToInt(t.Repeatable), t.UpdatedAt.Format(time.RFC3339Nano), t.ID,
	)
	if err != nil {
		return t, fmt.Errorf("update task: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return t, fmt.Errorf("task %d not found", t.ID)
	}
	return t, nil
}

// DeleteTask deletes a task by ID.
func (s *Store) DeleteTask(id int64) error {
	res, err := s.db.Exec(`DELETE FROM tasks WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("task %d not found", id)
	}
	return nil
}

// ListTasks returns all tasks ordered by completion state and creation time.
func (s *Store) ListTasks() ([]model.Task, error) {
	rows, err := s.db.Query(
		`SELECT id, title, notes, tags_json, estimated_minutes, difficulty, priority, due_date, repeatable, completed, completed_count, last_completed_at, created_at, updated_at
		 FROM tasks
		 ORDER BY completed ASC, id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

	var tasks []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

// CompleteResult describes the outcome of completing a bounty.
type CompleteResult struct {
	Task          model.Task
	Bank          model.Bank
	RewardSeconds int
	Entry         model.CompletionEntry
}

// CompleteTask marks a task complete (or increments completed_count if repeatable),
// calculates the reward using current settings, adds it to the bank, and records a completion log entry.
func (s *Store) CompleteTask(taskID int64) (CompleteResult, error) {
	var out CompleteResult
	settings, err := s.GetSettings()
	if err != nil {
		return out, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return out, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRow(
		`SELECT id, title, notes, tags_json, estimated_minutes, difficulty, priority, due_date, repeatable, completed, completed_count, last_completed_at, created_at, updated_at
		 FROM tasks WHERE id = ?`,
		taskID,
	)
	t, err := scanTask(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return out, fmt.Errorf("task %d not found", taskID)
		}
		return out, err
	}
	if t.Completed && !t.Repeatable {
		return out, fmt.Errorf("task %d is already completed", taskID)
	}

	now := time.Now().UTC()
	rewardSec := model.RewardSeconds(t.EstimatedMinutes, t.Difficulty, settings)

	t.CompletedCount++
	t.LastCompletedAt = &now
	t.UpdatedAt = now
	if !t.Repeatable {
		t.Completed = true
	}

	if _, err := tx.Exec(
		`UPDATE tasks SET completed = ?, completed_count = ?, last_completed_at = ?, updated_at = ? WHERE id = ?`,
		boolToInt(t.Completed), t.CompletedCount, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), t.ID,
	); err != nil {
		return out, fmt.Errorf("update completed task: %w", err)
	}

	if _, err := tx.Exec(
		`UPDATE bank SET banked_seconds = banked_seconds + ?, total_earned_seconds = total_earned_seconds + ? WHERE id = 1`,
		rewardSec, rewardSec,
	); err != nil {
		return out, fmt.Errorf("credit bank: %w", err)
	}

	entryRes, err := tx.Exec(
		`INSERT INTO completions (task_id, task_title, difficulty, estimated_minutes, reward_seconds, completed_at) VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID, t.Title, string(t.Difficulty), t.EstimatedMinutes, rewardSec, now.Format(time.RFC3339Nano),
	)
	if err != nil {
		return out, fmt.Errorf("insert completion: %w", err)
	}
	entryID, _ := entryRes.LastInsertId()

	var bank model.Bank
	if err := tx.QueryRow(`SELECT banked_seconds, total_earned_seconds, total_spent_seconds FROM bank WHERE id = 1`).
		Scan(&bank.BankedSeconds, &bank.TotalEarnedSeconds, &bank.TotalSpentSeconds); err != nil {
		return out, fmt.Errorf("read bank: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return out, fmt.Errorf("commit completion: %w", err)
	}

	out.Task = t
	out.Bank = bank
	out.RewardSeconds = rewardSec
	out.Entry = model.CompletionEntry{
		ID:               entryID,
		TaskID:           t.ID,
		TaskTitle:        t.Title,
		Difficulty:       t.Difficulty,
		EstimatedMinutes: t.EstimatedMinutes,
		RewardSeconds:    rewardSec,
		CompletedAt:      now,
	}
	return out, nil
}

// ReopenTask sets a completed non-repeatable task back to open, removes its most recent
// completion log entry, and deducts that reward from the bank.
func (s *Store) ReopenTask(taskID int64) (model.Bank, int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.Bank{}, 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var completed int
	if err := tx.QueryRow(`SELECT completed FROM tasks WHERE id = ?`, taskID).Scan(&completed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Bank{}, 0, fmt.Errorf("task %d not found", taskID)
		}
		return model.Bank{}, 0, fmt.Errorf("query task: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.Exec(
		`UPDATE tasks SET completed = 0, completed_count = MAX(0, completed_count - 1), updated_at = ? WHERE id = ?`,
		now, taskID,
	); err != nil {
		return model.Bank{}, 0, fmt.Errorf("reopen task: %w", err)
	}

	var compID int64
	var rewardSec int
	err = tx.QueryRow(`SELECT id, reward_seconds FROM completions WHERE task_id = ? ORDER BY id DESC LIMIT 1`, taskID).
		Scan(&compID, &rewardSec)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return model.Bank{}, 0, fmt.Errorf("find completion: %w", err)
	}
	if err == nil {
		if _, err := tx.Exec(`DELETE FROM completions WHERE id = ?`, compID); err != nil {
			return model.Bank{}, 0, fmt.Errorf("delete completion: %w", err)
		}
	}

	bank, err := deductRewardTx(tx, rewardSec)
	if err != nil {
		return model.Bank{}, 0, err
	}
	if err := tx.Commit(); err != nil {
		return model.Bank{}, 0, fmt.Errorf("commit reopen: %w", err)
	}
	return bank, rewardSec, nil
}

// DeleteCompletion removes a reward log entry and deducts its reward seconds from the bank.
func (s *Store) DeleteCompletion(completionID int64) (model.Bank, int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.Bank{}, 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var taskID int64
	var rewardSec int
	if err := tx.QueryRow(`SELECT task_id, reward_seconds FROM completions WHERE id = ?`, completionID).
		Scan(&taskID, &rewardSec); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.Bank{}, 0, fmt.Errorf("completion %d not found", completionID)
		}
		return model.Bank{}, 0, fmt.Errorf("query completion: %w", err)
	}

	if _, err := tx.Exec(`DELETE FROM completions WHERE id = ?`, completionID); err != nil {
		return model.Bank{}, 0, fmt.Errorf("delete completion: %w", err)
	}
	if _, err := tx.Exec(`UPDATE tasks SET completed_count = MAX(0, completed_count - 1) WHERE id = ?`, taskID); err != nil {
		return model.Bank{}, 0, fmt.Errorf("decrement task count: %w", err)
	}

	bank, err := deductRewardTx(tx, rewardSec)
	if err != nil {
		return model.Bank{}, 0, err
	}
	if err := tx.Commit(); err != nil {
		return model.Bank{}, 0, fmt.Errorf("commit delete completion: %w", err)
	}
	return bank, rewardSec, nil
}

func deductRewardTx(tx *sql.Tx, rewardSec int) (model.Bank, error) {
	var bank model.Bank
	if err := tx.QueryRow(`SELECT banked_seconds, total_earned_seconds, total_spent_seconds FROM bank WHERE id = 1`).
		Scan(&bank.BankedSeconds, &bank.TotalEarnedSeconds, &bank.TotalSpentSeconds); err != nil {
		return bank, fmt.Errorf("read bank: %w", err)
	}
	if rewardSec > 0 {
		bank.BankedSeconds = max(0, bank.BankedSeconds-rewardSec)
		bank.TotalEarnedSeconds = max(0, bank.TotalEarnedSeconds-rewardSec)
		if _, err := tx.Exec(
			`UPDATE bank SET banked_seconds = ?, total_earned_seconds = ? WHERE id = 1`,
			bank.BankedSeconds, bank.TotalEarnedSeconds,
		); err != nil {
			return bank, fmt.Errorf("deduct bank: %w", err)
		}
	}
	return bank, nil
}

// GetBank retrieves the current banked and cumulative reward seconds.
func (s *Store) GetBank() (model.Bank, error) {
	var b model.Bank
	err := s.db.QueryRow(`SELECT banked_seconds, total_earned_seconds, total_spent_seconds FROM bank WHERE id = 1`).
		Scan(&b.BankedSeconds, &b.TotalEarnedSeconds, &b.TotalSpentSeconds)
	if err != nil {
		return b, fmt.Errorf("get bank: %w", err)
	}
	return b, nil
}

// SaveBank persists the current bank state.
func (s *Store) SaveBank(b model.Bank) error {
	if b.BankedSeconds < 0 {
		b.BankedSeconds = 0
	}
	_, err := s.db.Exec(
		`UPDATE bank SET banked_seconds = ?, total_earned_seconds = ?, total_spent_seconds = ? WHERE id = 1`,
		b.BankedSeconds, b.TotalEarnedSeconds, b.TotalSpentSeconds,
	)
	if err != nil {
		return fmt.Errorf("save bank: %w", err)
	}
	return nil
}

// GetSettings retrieves the configured formula multipliers, UI color mode/theme, and notification toggles.
func (s *Store) GetSettings() (model.Settings, error) {
	var cfg model.Settings
	var bell, desktop, useTerm int
	err := s.db.QueryRow(
		`SELECT base_constant, easy_mult, medium_mult, hard_mult, terminal_bell, desktop_notify, use_terminal_colors, theme FROM settings WHERE id = 1`,
	).Scan(&cfg.BaseConstant, &cfg.EasyMultiplier, &cfg.MediumMultiplier, &cfg.HardMultiplier, &bell, &desktop, &useTerm, &cfg.Theme)
	if err != nil {
		return cfg, fmt.Errorf("get settings: %w", err)
	}
	cfg.TerminalBell = bell != 0
	cfg.DesktopNotify = desktop != 0
	cfg.UseTerminalColors = useTerm != 0
	cfg.Theme = model.NormalizeTheme(cfg.Theme)
	return cfg, nil
}

// SaveSettings updates the configured formula multipliers, UI color mode/theme, and notification toggles.
func (s *Store) SaveSettings(cfg model.Settings) error {
	_, err := s.db.Exec(
		`UPDATE settings SET base_constant = ?, easy_mult = ?, medium_mult = ?, hard_mult = ?, terminal_bell = ?, desktop_notify = ?, use_terminal_colors = ?, theme = ? WHERE id = 1`,
		cfg.BaseConstant, cfg.EasyMultiplier, cfg.MediumMultiplier, cfg.HardMultiplier,
		boolToInt(cfg.TerminalBell), boolToInt(cfg.DesktopNotify), boolToInt(cfg.UseTerminalColors), model.NormalizeTheme(cfg.Theme),
	)
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

// ListCompletions returns recent bounty completions newest first.
func (s *Store) ListCompletions(limit int) ([]model.CompletionEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT id, task_id, task_title, difficulty, estimated_minutes, reward_seconds, completed_at
		 FROM completions ORDER BY id DESC LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query completions: %w", err)
	}
	defer rows.Close()

	var entries []model.CompletionEntry
	for rows.Next() {
		var e model.CompletionEntry
		var diffStr, tsStr string
		if err := rows.Scan(&e.ID, &e.TaskID, &e.TaskTitle, &diffStr, &e.EstimatedMinutes, &e.RewardSeconds, &tsStr); err != nil {
			return nil, fmt.Errorf("scan completion: %w", err)
		}
		e.Difficulty = model.ParseDifficulty(diffStr)
		if ts, err := time.Parse(time.RFC3339Nano, tsStr); err == nil {
			e.CompletedAt = ts.Local()
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// GetLastTaskDefaults returns the title and estimated minutes of the most recently created task.
func (s *Store) GetLastTaskDefaults() (string, int, error) {
	var title string
	var mins int
	if err := s.db.QueryRow(`SELECT last_task_title, last_task_minutes FROM settings WHERE id = 1`).Scan(&title, &mins); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", 30, fmt.Errorf("get last task defaults: %w", err)
	}
	if mins <= 0 {
		mins = 30
	}
	if title != "" {
		return title, mins, nil
	}
	err := s.db.QueryRow(`SELECT title, estimated_minutes FROM tasks ORDER BY id DESC LIMIT 1`).Scan(&title, &mins)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 30, nil
	}
	if err != nil {
		return "", 30, fmt.Errorf("fallback last task defaults: %w", err)
	}
	if mins <= 0 {
		mins = 30
	}
	return title, mins, nil
}

// GetLastTaskTitle returns the title of the most recently created task, if any.
func (s *Store) GetLastTaskTitle() (string, error) {
	title, _, err := s.GetLastTaskDefaults()
	return title, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(row rowScanner) (model.Task, error) {
	var t model.Task
	var tagsJSON, diffStr, prioStr, createdStr, updatedStr string
	var lastComp sql.NullString
	var repInt, compInt int

	err := row.Scan(
		&t.ID, &t.Title, &t.Notes, &tagsJSON, &t.EstimatedMinutes,
		&diffStr, &prioStr, &t.DueDate, &repInt, &compInt,
		&t.CompletedCount, &lastComp, &createdStr, &updatedStr,
	)
	if err != nil {
		return t, err
	}

	_ = json.Unmarshal([]byte(tagsJSON), &t.Tags)
	t.Difficulty = model.ParseDifficulty(diffStr)
	t.Priority = model.ParsePriority(prioStr)
	t.Repeatable = repInt != 0
	t.Completed = compInt != 0
	if lastComp.Valid && lastComp.String != "" {
		if ts, err := time.Parse(time.RFC3339Nano, lastComp.String); err == nil {
			local := ts.Local()
			t.LastCompletedAt = &local
		}
	}
	if ts, err := time.Parse(time.RFC3339Nano, createdStr); err == nil {
		t.CreatedAt = ts.Local()
	}
	if ts, err := time.Parse(time.RFC3339Nano, updatedStr); err == nil {
		t.UpdatedAt = ts.Local()
	}
	return t, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func formatNullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}
