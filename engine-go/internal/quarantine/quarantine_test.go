package quarantine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
)

func TestQuarantineAddListRestorePurge(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	_ = os.MkdirAll(srcDir, 0o755)
	f1 := filepath.Join(srcDir, "dup.pdf")
	f2 := filepath.Join(srcDir, "old.mp3")
	_ = os.WriteFile(f1, []byte("pdf-bytes"), 0o644)
	_ = os.WriteFile(f2, []byte("mp3-bytes"), 0o644)

	st, err := store.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mgr := NewManager(st, tmp)
	addRes, err := mgr.Add("", []types.QuarantineInput{
		{OriginalPath: f1, FileName: "dup.pdf", Category: types.CategoryDocument, Size: 9},
		{OriginalPath: f2, FileName: "old.mp3", Category: types.CategoryAudio, Size: 9},
	})
	if err != nil || addRes.ProcessedCount != 2 {
		t.Fatalf("Add failed: %+v err=%v", addRes, err)
	}

	items, err := mgr.List()
	if err != nil || len(items) != 2 {
		t.Fatalf("expected 2 quarantined items, got %d err=%v", len(items), err)
	}

	restRes := mgr.Restore([]string{items[0].ID})
	if restRes.ProcessedCount != 1 {
		t.Fatalf("Restore failed: %+v", restRes)
	}

	purgeRes := mgr.Purge([]string{items[1].ID})
	if purgeRes.ProcessedCount != 1 {
		t.Fatalf("Purge failed: %+v", purgeRes)
	}

	remaining, _ := mgr.List()
	if len(remaining) != 0 {
		t.Fatalf("expected 0 remaining quarantined items, got %d", len(remaining))
	}
}
