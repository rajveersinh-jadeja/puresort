package organizer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
)

// Mover safely executes organized moves (cross-drive aware) and supports Undo.
type Mover struct {
	store *store.Store
}

func NewMover(s *store.Store) *Mover {
	return &Mover{store: s}
}

// Execute runs all planned moves and records a single undoable batch in SQLite.
func (m *Mover) Execute(req types.ExecuteMoveRequest) (types.ExecuteMoveResponse, error) {
	batchID := fmt.Sprintf("batch_%d", time.Now().UnixNano())
	resp := types.ExecuteMoveResponse{
		BatchID: batchID,
	}
	if len(req.Moves) == 0 {
		return resp, nil
	}

	var succeeded []types.PlannedMove
	srcParents := make(map[string]struct{})
	for _, mv := range req.Moves {
		if strings.EqualFold(filepath.Clean(mv.SourcePath), filepath.Clean(mv.DestinationPath)) {
			continue
		}
		finalDest := EnsureNonCollidingOnDisk(mv.DestinationPath)
		if err := MoveFileSafe(mv.SourcePath, finalDest); err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", mv.SourcePath, err))
			continue
		}
		srcParents[filepath.Dir(mv.SourcePath)] = struct{}{}
		mv.DestinationPath = finalDest
		succeeded = append(succeeded, mv)
		resp.MovedCount++
		resp.MovedBytes += mv.Size
	}

	if req.CleanupEmptyFolders && len(srcParents) > 0 {
		cleanupEmptyParents(srcParents)
	}

	if len(succeeded) > 0 {
		if err := m.store.RecordBatch(batchID, req.DestinationDir, succeeded); err != nil {
			resp.Errors = append(resp.Errors, "failed to record undo log: "+err.Error())
		}
	}
	return resp, nil
}

// UndoBatch reverses a recorded organization batch.
func (m *Mover) UndoBatch(batchID string) (types.UndoBatchResponse, error) {
	resp := types.UndoBatchResponse{BatchID: batchID}
	items, undone, err := m.store.GetBatchItems(batchID)
	if err != nil {
		return resp, err
	}
	if undone {
		return resp, errors.New("batch has already been undone")
	}

	for _, it := range items {
		restoreTarget := EnsureNonCollidingOnDisk(it.SourcePath)
		if err := MoveFileSafe(it.DestinationPath, restoreTarget); err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", it.DestinationPath, err))
			continue
		}
		resp.RestoredCount++
	}

	if resp.RestoredCount > 0 && resp.FailedCount == 0 {
		_ = m.store.MarkBatchUndone(batchID)
	}
	return resp, nil
}

// EnsureNonCollidingOnDisk appends (1), (2), ... if dest already exists.
func EnsureNonCollidingOnDisk(dest string) string {
	if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
		return dest
	}
	ext := filepath.Ext(dest)
	stem := strings.TrimSuffix(dest, ext)
	for i := 1; i < 10000; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return fmt.Sprintf("%s (%d)%s", stem, time.Now().UnixNano(), ext)
}

// MoveFileSafe attempts os.Rename first and falls back to SHA-256 verified cross-volume copy + delete.
func MoveFileSafe(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	srcHash, err := copyAndHash(src, dst+".vc_tmp")
	if err != nil {
		_ = os.Remove(dst + ".vc_tmp")
		return err
	}
	dstHash, err := hashFile(dst + ".vc_tmp")
	if err != nil || srcHash != dstHash {
		_ = os.Remove(dst + ".vc_tmp")
		return fmt.Errorf("cross-volume verification mismatch: %v", err)
	}
	if err := os.Rename(dst+".vc_tmp", dst); err != nil {
		_ = os.Remove(dst + ".vc_tmp")
		return err
	}
	return os.Remove(src)
}

func copyAndHash(src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return "", err
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
	if err != nil {
		return "", err
	}
	defer out.Close()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		return "", err
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cleanupEmptyParents(dirs map[string]struct{}) {
	for dir := range dirs {
		cur := dir
		for i := 0; i < 6; i++ {
			entries, err := os.ReadDir(cur)
			if err != nil || len(entries) > 0 {
				break
			}
			if err := os.Remove(cur); err != nil {
				break
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
}
