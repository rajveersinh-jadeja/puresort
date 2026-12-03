package store

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/vaultclean/engine/internal/types"
	_ "modernc.org/sqlite"
)

// Store wraps pure-Go SQLite persistence for AI classification cache and undo batches.
type Store struct {
	db *sql.DB
}

func Open(dataDir string) (*Store, error) {
	dbPath := filepath.Join(dataDir, "vaultclean.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
		db.Close()
		return nil, err
	}
	schema := `
	CREATE TABLE IF NOT EXISTS ai_cache (
		blake3 TEXT PRIMARY KEY,
		kind TEXT NOT NULL,
		payload_json TEXT NOT NULL,
		created_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS move_batches (
		batch_id TEXT PRIMARY KEY,
		created_at TEXT NOT NULL,
		destination_dir TEXT NOT NULL,
		moved_count INTEGER NOT NULL,
		total_bytes INTEGER NOT NULL,
		undone INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS move_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		batch_id TEXT NOT NULL,
		source_path TEXT NOT NULL,
		destination_path TEXT NOT NULL,
		blake3 TEXT NOT NULL,
		size INTEGER NOT NULL,
		FOREIGN KEY(batch_id) REFERENCES move_batches(batch_id)
	);
	CREATE INDEX IF NOT EXISTS idx_move_items_batch ON move_items(batch_id);
	CREATE TABLE IF NOT EXISTS quarantine_items (
		id TEXT PRIMARY KEY,
		original_path TEXT NOT NULL,
		quarantine_path TEXT NOT NULL,
		file_name TEXT NOT NULL,
		category TEXT NOT NULL,
		size INTEGER NOT NULL,
		blake3 TEXT NOT NULL,
		quarantined_at TEXT NOT NULL,
		restored INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS automation_rules (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		watch_path TEXT NOT NULL,
		interval_minutes INTEGER NOT NULL,
		action TEXT NOT NULL,
		destination_dir TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		last_run_at TEXT NOT NULL DEFAULT '',
		last_summary TEXT NOT NULL DEFAULT ''
	);
	`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) GetAICache(blake3 string, out any) (bool, error) {
	if blake3 == "" {
		return false, nil
	}
	var raw string
	err := s.db.QueryRow(`SELECT payload_json FROM ai_cache WHERE blake3 = ?`, blake3).Scan(&raw)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(raw), out); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) PutAICache(blake3, kind string, val any) error {
	if blake3 == "" {
		return nil
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO ai_cache (blake3, kind, payload_json, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(blake3) DO UPDATE SET payload_json=excluded.payload_json, created_at=excluded.created_at`,
		blake3, kind, string(raw), time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (s *Store) RecordBatch(batchID, destinationDir string, items []types.PlannedMove) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var totalBytes uint64
	for _, it := range items {
		totalBytes += it.Size
	}

	_, err = tx.Exec(
		`INSERT INTO move_batches (batch_id, created_at, destination_dir, moved_count, total_bytes, undone)
		 VALUES (?, ?, ?, ?, ?, 0)`,
		batchID, time.Now().UTC().Format(time.RFC3339), destinationDir, len(items), int64(totalBytes),
	)
	if err != nil {
		return err
	}

	stmt, err := tx.Prepare(`INSERT INTO move_items (batch_id, source_path, destination_path, blake3, size) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, it := range items {
		if _, err := stmt.Exec(batchID, it.SourcePath, it.DestinationPath, it.Blake3, int64(it.Size)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListBatches() ([]types.MoveBatchSummary, error) {
	rows, err := s.db.Query(`SELECT batch_id, created_at, destination_dir, moved_count, total_bytes, undone FROM move_batches ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []types.MoveBatchSummary
	for rows.Next() {
		var b types.MoveBatchSummary
		var total int64
		var undone int
		if err := rows.Scan(&b.BatchID, &b.CreatedAt, &b.DestinationDir, &b.MovedCount, &total, &undone); err != nil {
			return nil, err
		}
		b.TotalBytes = uint64(total)
		b.Undone = undone != 0
		out = append(out, b)
	}
	return out, rows.Err()
}

type MoveItemRecord struct {
	SourcePath      string
	DestinationPath string
	Blake3          string
}

func (s *Store) GetBatchItems(batchID string) ([]MoveItemRecord, bool, error) {
	var undone int
	err := s.db.QueryRow(`SELECT undone FROM move_batches WHERE batch_id = ?`, batchID).Scan(&undone)
	if err != nil {
		return nil, false, err
	}
	rows, err := s.db.Query(`SELECT source_path, destination_path, blake3 FROM move_items WHERE batch_id = ? ORDER BY id DESC`, batchID)
	if err != nil {
		return nil, undone != 0, err
	}
	defer rows.Close()

	var items []MoveItemRecord
	for rows.Next() {
		var r MoveItemRecord
		if err := rows.Scan(&r.SourcePath, &r.DestinationPath, &r.Blake3); err != nil {
			return nil, undone != 0, err
		}
		items = append(items, r)
	}
	return items, undone != 0, rows.Err()
}

func (s *Store) MarkBatchUndone(batchID string) error {
	_, err := s.db.Exec(`UPDATE move_batches SET undone = 1 WHERE batch_id = ?`, batchID)
	return err
}

func (s *Store) InsertQuarantineItem(it types.QuarantineItem) error {
	_, err := s.db.Exec(
		`INSERT INTO quarantine_items (id, original_path, quarantine_path, file_name, category, size, blake3, quarantined_at, restored)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		it.ID, it.OriginalPath, it.QuarantinePath, it.FileName, string(it.Category), int64(it.Size), it.Blake3, it.QuarantinedAt,
	)
	return err
}

func (s *Store) ListQuarantineItems() ([]types.QuarantineItem, error) {
	rows, err := s.db.Query(
		`SELECT id, original_path, quarantine_path, file_name, category, size, blake3, quarantined_at, restored
		 FROM quarantine_items WHERE restored = 0 ORDER BY quarantined_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []types.QuarantineItem
	for rows.Next() {
		var it types.QuarantineItem
		var sz int64
		var rest int
		if err := rows.Scan(&it.ID, &it.OriginalPath, &it.QuarantinePath, &it.FileName, &it.Category, &sz, &it.Blake3, &it.QuarantinedAt, &rest); err != nil {
			return nil, err
		}
		it.Size = uint64(sz)
		it.Restored = rest != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) GetQuarantineItem(id string) (types.QuarantineItem, error) {
	var it types.QuarantineItem
	var sz int64
	var rest int
	err := s.db.QueryRow(
		`SELECT id, original_path, quarantine_path, file_name, category, size, blake3, quarantined_at, restored
		 FROM quarantine_items WHERE id = ?`, id,
	).Scan(&it.ID, &it.OriginalPath, &it.QuarantinePath, &it.FileName, &it.Category, &sz, &it.Blake3, &it.QuarantinedAt, &rest)
	it.Size = uint64(sz)
	it.Restored = rest != 0
	return it, err
}

func (s *Store) MarkQuarantineRestored(id string) error {
	_, err := s.db.Exec(`UPDATE quarantine_items SET restored = 1 WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteQuarantineRecord(id string) error {
	_, err := s.db.Exec(`DELETE FROM quarantine_items WHERE id = ?`, id)
	return err
}

func (s *Store) UpsertAutomationRule(r types.AutomationRule) error {
	en := 0
	if r.Enabled {
		en = 1
	}
	_, err := s.db.Exec(
		`INSERT INTO automation_rules (id, name, watch_path, interval_minutes, action, destination_dir, enabled, last_run_at, last_summary)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, watch_path=excluded.watch_path, interval_minutes=excluded.interval_minutes,
			action=excluded.action, destination_dir=excluded.destination_dir, enabled=excluded.enabled`,
		r.ID, r.Name, r.WatchPath, r.IntervalMinutes, r.Action, r.DestinationDir, en, r.LastRunAt, r.LastSummary,
	)
	return err
}

func (s *Store) UpdateAutomationRun(id, lastRunAt, lastSummary string) error {
	_, err := s.db.Exec(`UPDATE automation_rules SET last_run_at = ?, last_summary = ? WHERE id = ?`, lastRunAt, lastSummary, id)
	return err
}

func (s *Store) ListAutomationRules() ([]types.AutomationRule, error) {
	rows, err := s.db.Query(
		`SELECT id, name, watch_path, interval_minutes, action, destination_dir, enabled, last_run_at, last_summary
		 FROM automation_rules ORDER BY name ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []types.AutomationRule
	for rows.Next() {
		var r types.AutomationRule
		var en int
		if err := rows.Scan(&r.ID, &r.Name, &r.WatchPath, &r.IntervalMinutes, &r.Action, &r.DestinationDir, &en, &r.LastRunAt, &r.LastSummary); err != nil {
			return nil, err
		}
		r.Enabled = en != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) DeleteAutomationRule(id string) error {
	_, err := s.db.Exec(`DELETE FROM automation_rules WHERE id = ?`, id)
	return err
}

func (s *Store) GetOverviewStats() types.OverviewStats {
	var st types.OverviewStats
	var qBytes, mBytes sql.NullInt64
	_ = s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(size), 0) FROM quarantine_items WHERE restored = 0`).Scan(&st.QuarantinedCount, &qBytes)
	st.QuarantinedBytes = uint64(qBytes.Int64)

	_ = s.db.QueryRow(`SELECT COUNT(*) FROM automation_rules WHERE enabled = 1`).Scan(&st.ActiveRulesCount)
	_ = s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(moved_count), 0), COALESCE(SUM(total_bytes), 0) FROM move_batches WHERE undone = 0`).
		Scan(&st.MoveBatchesCount, &st.TotalMovedFiles, &mBytes)
	st.TotalMovedBytes = uint64(mBytes.Int64)
	return st
}
