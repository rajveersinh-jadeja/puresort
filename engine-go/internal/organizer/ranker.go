package organizer

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vaultclean/engine/internal/types"
)

// RankDuplicates picks the best copy to keep in each DuplicateGroup.
func RankDuplicates(groups []types.DuplicateGroup, rules types.OrganizeRules) []types.DuplicateGroup {
	out := make([]types.DuplicateGroup, len(groups))
	for i, g := range groups {
		if len(g.Files) == 0 {
			out[i] = g
			continue
		}
		ranked := make([]types.ScannedFile, len(g.Files))
		copy(ranked, g.Files)

		sort.SliceStable(ranked, func(a, b int) bool {
			sa := scoreFile(ranked[a], g.Category, rules)
			sb := scoreFile(ranked[b], g.Category, rules)
			if sa != sb {
				return sa > sb
			}
			// Prefer shorter cleaner paths, then older modified timestamp
			if len(ranked[a].Path) != len(ranked[b].Path) {
				return len(ranked[a].Path) < len(ranked[b].Path)
			}
			return ranked[a].ModifiedUnix < ranked[b].ModifiedUnix
		})

		best := ranked[0]
		var reclaim uint64
		for _, f := range ranked[1:] {
			reclaim += f.Size
		}

		g.Files = ranked
		g.KeepFileID = best.ID
		g.KeepReason = explainKeep(best, g.MatchType, rules)
		g.ReclaimBytes = reclaim
		out[i] = g
	}
	return out
}

func scoreFile(f types.ScannedFile, cat types.MediaCategory, rules types.OrganizeRules) int64 {
	var score int64
	ext := strings.ToLower(f.Extension)

	switch cat {
	case types.CategoryAudio:
		if rules.PreferKeepLossless {
			switch ext {
			case "flac", "wav", "alac", "aiff":
				score += 100_000
			case "m4a", "aac", "opus", "ogg":
				score += 40_000
			case "mp3":
				score += 20_000
			}
		}
		score += int64(f.BitrateKbps) * 10
		score += int64(f.SampleRate) / 100
		if f.ReleaseYear > 0 {
			if rules.PreferKeepNewGen && f.ReleaseYear >= rules.OldGenCutoffYear {
				score += 5_000
			} else if !rules.PreferKeepNewGen && f.ReleaseYear < rules.OldGenCutoffYear {
				score += 2_000
			}
		}
		if f.Title != "" && f.Artist != "" {
			score += 1_000
		}
	case types.CategoryImage, types.CategoryVideo:
		pixels := int64(f.Width) * int64(f.Height)
		score += pixels
		score += int64(f.Size / 1024)
		if f.ExifYear > 0 {
			score += 1_000
		}
	default:
		score += int64(f.Size)
	}
	return score
}

func explainKeep(best types.ScannedFile, matchType string, rules types.OrganizeRules) string {
	ext := strings.ToUpper(best.Extension)
	switch best.Category {
	case types.CategoryAudio:
		if isLosslessExt(best.Extension) && rules.PreferKeepLossless {
			return fmt.Sprintf("Lossless %s (%dkbps)", ext, best.BitrateKbps)
		}
		if best.BitrateKbps > 0 {
			return fmt.Sprintf("Highest audio quality (%s %dkbps)", ext, best.BitrateKbps)
		}
		return fmt.Sprintf("Best tagged copy (%s)", ext)
	case types.CategoryImage, types.CategoryVideo:
		if best.Width > 0 && best.Height > 0 {
			return fmt.Sprintf("Highest resolution (%dx%d %s)", best.Width, best.Height, ext)
		}
	}
	if matchType == "exact" {
		return "Shortest path / original copy"
	}
	return "Highest quality copy"
}

func isLosslessExt(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "flac", "wav", "alac", "aiff", "ape":
		return true
	default:
		return false
	}
}
