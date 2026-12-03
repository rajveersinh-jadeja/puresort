package organizer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
	"github.com/vaultclean/engine/internal/vault"
)

func TestSongOldGenVsNewGenAndQualityVersionClassification(t *testing.T) {
	rules := types.DefaultOrganizeRules()
	rules.UseAIClassification = false

	oldSong := types.ScannedFile{
		ID:          "s1",
		Name:        "Bohemian Rhapsody.flac",
		Extension:   "flac",
		Category:    types.CategoryAudio,
		Artist:      "Queen",
		ReleaseYear: 1975,
		BitrateKbps: 980,
	}
	newSong := types.ScannedFile{
		ID:          "s2",
		Name:        "Blinding Lights (2020 Remaster).mp3",
		Extension:   "mp3",
		Category:    types.CategoryAudio,
		Artist:      "The Weeknd",
		ReleaseYear: 2020,
		BitrateKbps: 320,
	}

	c1 := ClassifySong(oldSong, rules, nil)
	if c1.Era != "old_gen" || c1.QualityTier != "Lossless" || c1.Version != "Original" {
		t.Fatalf("unexpected old song classification: %+v", c1)
	}
	c2 := ClassifySong(newSong, rules, nil)
	if c2.Era != "new_gen" || c2.QualityTier != "High Quality Lossy" || c2.Version != "Remaster" {
		t.Fatalf("unexpected new song classification: %+v", c2)
	}
}

func TestRankDuplicatesPrefersLosslessAndHighRes(t *testing.T) {
	rules := types.DefaultOrganizeRules()
	groups := []types.DuplicateGroup{
		{
			GroupID:   "g1",
			MatchType: "smart_audio",
			Category:  types.CategoryAudio,
			Files: []types.ScannedFile{
				{ID: "mp3", Name: "track.mp3", Extension: "mp3", Category: types.CategoryAudio, Size: 5_000_000, BitrateKbps: 192},
				{ID: "flac", Name: "track.flac", Extension: "flac", Category: types.CategoryAudio, Size: 25_000_000, BitrateKbps: 1000},
			},
		},
		{
			GroupID:   "g2",
			MatchType: "perceptual_image",
			Category:  types.CategoryImage,
			Files: []types.ScannedFile{
				{ID: "small", Name: "photo_thumb.jpg", Extension: "jpg", Category: types.CategoryImage, Size: 120_000, Width: 800, Height: 600},
				{ID: "large", Name: "photo_orig.jpg", Extension: "jpg", Category: types.CategoryImage, Size: 2_400_000, Width: 4000, Height: 3000},
			},
		},
	}

	ranked := RankDuplicates(groups, rules)
	if ranked[0].KeepFileID != "flac" {
		t.Fatalf("expected flac to win audio ranking, got %s", ranked[0].KeepFileID)
	}
	if ranked[1].KeepFileID != "large" {
		t.Fatalf("expected large image to win ranking, got %s", ranked[1].KeepFileID)
	}
}

func TestPlanExecuteAndUndoRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "organized")
	_ = os.MkdirAll(srcDir, 0o755)

	songPath := filepath.Join(srcDir, "Classic Song (1998).flac")
	docPath := filepath.Join(srcDir, "Tax_Invoice_2024.pdf")
	if err := os.WriteFile(songPath, []byte("flac-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte("pdf-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	v, err := vault.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	planner := NewPlanner(v, st, nil)
	rules := types.DefaultOrganizeRules()
	rules.UseAIClassification = false

	plan, err := planner.BuildPlan(context.Background(), types.OrganizePlanRequest{
		DestinationDir: dstDir,
		Rules:          &rules,
		Files: []types.ScannedFile{
			{ID: "1", Path: songPath, Name: "Classic Song (1998).flac", Extension: "flac", Category: types.CategoryAudio, Size: 10, Artist: "Artist A", ReleaseYear: 1998},
			{ID: "2", Path: docPath, Name: "Tax_Invoice_2024.pdf", Extension: "pdf", Category: types.CategoryDocument, Size: 9, ModifiedUnix: 1710000000},
		},
	})
	if err != nil {
		t.Fatalf("BuildPlan: %v", err)
	}
	if len(plan.Moves) != 2 {
		t.Fatalf("expected 2 moves, got %d", len(plan.Moves))
	}
	if !strings.Contains(plan.Moves[0].RelativeDestination, "Old Gen") {
		t.Fatalf("expected Old Gen path for 1998 song, got %s", plan.Moves[0].RelativeDestination)
	}

	mover := NewMover(st)
	execRes, err := mover.Execute(types.ExecuteMoveRequest{
		DestinationDir: dstDir,
		Moves:          plan.Moves,
	})
	if err != nil || execRes.MovedCount != 2 || execRes.FailedCount != 0 {
		t.Fatalf("Execute failed: %+v err=%v", execRes, err)
	}
	if _, err := os.Stat(songPath); !os.IsNotExist(err) {
		t.Fatalf("expected source song to be moved away")
	}
	if _, err := os.Stat(plan.Moves[0].DestinationPath); err != nil {
		t.Fatalf("expected organized song at %s: %v", plan.Moves[0].DestinationPath, err)
	}

	undoRes, err := mover.UndoBatch(execRes.BatchID)
	if err != nil || undoRes.RestoredCount != 2 || undoRes.FailedCount != 0 {
		t.Fatalf("UndoBatch failed: %+v err=%v", undoRes, err)
	}
	if _, err := os.Stat(songPath); err != nil {
		t.Fatalf("expected song restored to %s: %v", songPath, err)
	}
}
