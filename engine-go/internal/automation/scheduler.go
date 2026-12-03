package automation

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
)

// Scheduler manages watch-folder automation rules and runs periodic checks.
type Scheduler struct {
	store *store.Store
}

func NewScheduler(s *store.Store) *Scheduler {
	return &Scheduler{store: s}
}

func (sc *Scheduler) List() ([]types.AutomationRule, error) {
	rules, err := sc.store.ListAutomationRules()
	if err != nil {
		return nil, err
	}
	if rules == nil {
		rules = []types.AutomationRule{}
	}
	return rules, nil
}

func (sc *Scheduler) Save(r types.AutomationRule) (types.AutomationRule, error) {
	if r.ID == "" {
		r.ID = fmt.Sprintf("auto_%d", time.Now().UnixNano())
	}
	if r.IntervalMinutes <= 0 {
		r.IntervalMinutes = 60
	}
	if r.Action == "" {
		r.Action = "notify"
	}
	if err := sc.store.UpsertAutomationRule(r); err != nil {
		return r, err
	}
	return r, nil
}

func (sc *Scheduler) Delete(id string) error {
	return sc.store.DeleteAutomationRule(id)
}

// RunRule inspects the watch path and records a summary of files/size seen.
func (sc *Scheduler) RunRule(id string) (types.AutomationRule, error) {
	rules, err := sc.List()
	if err != nil {
		return types.AutomationRule{}, err
	}
	var target *types.AutomationRule
	for i := range rules {
		if rules[i].ID == id {
			target = &rules[i]
			break
		}
	}
	if target == nil {
		return types.AutomationRule{}, fmt.Errorf("automation rule %s not found", id)
	}

	var fileCount int
	var totalBytes int64
	if info, err := os.Stat(target.WatchPath); err == nil && info.IsDir() {
		_ = filepath.WalkDir(target.WatchPath, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			fileCount++
			if fi, err := d.Info(); err == nil {
				totalBytes += fi.Size()
			}
			return nil
		})
	}

	now := time.Now().UTC().Format(time.RFC3339)
	summary := fmt.Sprintf("Checked %d files (%.1f MB) in %s", fileCount, float64(totalBytes)/(1024*1024), target.WatchPath)
	_ = sc.store.UpdateAutomationRun(target.ID, now, summary)
	target.LastRunAt = now
	target.LastSummary = summary
	return *target, nil
}
