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
