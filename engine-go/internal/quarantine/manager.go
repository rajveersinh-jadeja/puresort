package quarantine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vaultclean/engine/internal/organizer"
	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
)

// Manager handles moving files into Quarantine, listing, restoring, and purging.
type Manager struct {
	store          *store.Store
	defaultDataDir string
}

func NewManager(s *store.Store, dataDir string) *Manager {
	return &Manager{store: s, defaultDataDir: dataDir}
}

func (m *Manager) quarantineDir(customDir string) string {
	if strings.TrimSpace(customDir) != "" {
		return customDir
	}
	return filepath.Join(m.defaultDataDir, "Quarantine")
}

func (m *Manager) Add(customDir string, inputs []types.QuarantineInput) (types.QuarantineActionResponse, error) {
	qDir := m.quarantineDir(customDir)
	if err := os.MkdirAll(qDir, 0o755); err != nil {
		return types.QuarantineActionResponse{}, err
	}

	var resp types.QuarantineActionResponse
	for i, in := range inputs {
		id := fmt.Sprintf("q_%d_%d", time.Now().UnixNano(), i)
		name := filepath.Base(in.OriginalPath)
		if strings.TrimSpace(in.FileName) != "" {
			name = in.FileName
		}
		dest := organizer.EnsureNonCollidingOnDisk(filepath.Join(qDir, id+"_"+name))
		if err := organizer.MoveFileSafe(in.OriginalPath, dest); err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", in.OriginalPath, err))
			continue
		}
		item := types.QuarantineItem{
			ID:             id,
			OriginalPath:   in.OriginalPath,
			QuarantinePath: dest,
			FileName:       name,
			Category:       in.Category,
			Size:           in.Size,
			Blake3:         in.Blake3,
			QuarantinedAt:  time.Now().UTC().Format(time.RFC3339),
		}
		if err := m.store.InsertQuarantineItem(item); err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, err.Error())
			continue
		}
		resp.ProcessedCount++
		resp.TotalBytes += in.Size
	}
	return resp, nil
}

func (m *Manager) List() ([]types.QuarantineItem, error) {
	items, err := m.store.ListQuarantineItems()
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []types.QuarantineItem{}
	}
	return items, nil
}

func (m *Manager) Restore(ids []string) types.QuarantineActionResponse {
	var resp types.QuarantineActionResponse
	for _, id := range ids {
		it, err := m.store.GetQuarantineItem(id)
		if err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", id, err))
			continue
		}
		target := organizer.EnsureNonCollidingOnDisk(it.OriginalPath)
		if err := organizer.MoveFileSafe(it.QuarantinePath, target); err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", it.FileName, err))
			continue
		}
		_ = m.store.MarkQuarantineRestored(id)
		resp.ProcessedCount++
		resp.TotalBytes += it.Size
	}
	return resp
}

func (m *Manager) Purge(ids []string) types.QuarantineActionResponse {
	var resp types.QuarantineActionResponse
	for _, id := range ids {
		it, err := m.store.GetQuarantineItem(id)
		if err != nil {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", id, err))
			continue
		}
		if err := os.Remove(it.QuarantinePath); err != nil && !os.IsNotExist(err) {
			resp.FailedCount++
			resp.Errors = append(resp.Errors, fmt.Sprintf("%s: %v", it.FileName, err))
			continue
		}
		_ = m.store.DeleteQuarantineRecord(id)
		resp.ProcessedCount++
		resp.TotalBytes += it.Size
	}
	return resp
}
