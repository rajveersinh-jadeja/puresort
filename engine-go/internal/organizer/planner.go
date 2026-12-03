package organizer

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vaultclean/engine/internal/ai"
	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
	"github.com/vaultclean/engine/internal/vault"
)

var yearPattern = regexp.MustCompile(`\b(19[5-9]\d|20[0-3]\d)\b`)

// Planner builds deterministic + AI-enriched destination paths.
type Planner struct {
	vault *vault.Vault
	store *store.Store
	ai    *ai.Client
}

func NewPlanner(v *vault.Vault, s *store.Store, aiClient *ai.Client) *Planner {
	return &Planner{vault: v, store: s, ai: aiClient}
}

// BuildPlan resolves every remaining unique file into an organized destination path.
func (p *Planner) BuildPlan(ctx context.Context, req types.OrganizePlanRequest) (types.OrganizePlanResponse, error) {
	settings := p.vault.GetSettings()
	rules := settings.Rules
	if req.Rules != nil {
		rules = *req.Rules
	}
	if rules.OldGenCutoffYear == 0 {
		rules.OldGenCutoffYear = 2010
	}
	if strings.TrimSpace(rules.OldGenLabel) == "" {
		rules.OldGenLabel = fmt.Sprintf("Old Gen (Pre-%d)", rules.OldGenCutoffYear)
	}
	if strings.TrimSpace(rules.NewGenLabel) == "" {
		rules.NewGenLabel = fmt.Sprintf("New Gen (%d+)", rules.OldGenCutoffYear)
	}

	aiAudioHints := make(map[string]ai.SongHintOutput)
	aiDocTopics := make(map[string]string)
	aiEnriched := 0

	if rules.UseAIClassification && p.ai != nil {
		apiKey, model, baseURL, hasKey := p.vault.GetDecryptedProvider(settings.ActiveProvider)
		if hasKey {
			var missingSongs []ai.SongHintInput
			var docInputs []ai.DocHintInput

			for _, f := range req.Files {
				switch f.Category {
				case types.CategoryAudio:
					var cached ai.SongHintOutput
					if ok, _ := p.store.GetAICache(f.Blake3, &cached); ok && cached.ReleaseYear > 0 {
						aiAudioHints[f.ID] = cached
						aiEnriched++
						continue
					}
					if f.ReleaseYear == 0 && extractYearFromText(f.Name+" "+f.Path) == 0 {
						missingSongs = append(missingSongs, ai.SongHintInput{
							ID:       f.ID,
							Filename: f.Name,
							Title:    f.Title,
							Artist:   f.Artist,
							Album:    f.Album,
						})
					}
				case types.CategoryDocument:
					var cachedTopic string
					if ok, _ := p.store.GetAICache(f.Blake3, &cachedTopic); ok && cachedTopic != "" {
						aiDocTopics[f.ID] = cachedTopic
						aiEnriched++
						continue
					}
					docInputs = append(docInputs, ai.DocHintInput{
						ID:        f.ID,
						Filename:  f.Name,
						Extension: f.Extension,
					})
				}
			}

			if len(missingSongs) > 0 {
				if res, err := p.ai.ClassifySongs(ctx, settings.ActiveProvider, apiKey, model, baseURL, missingSongs); err == nil {
					for id, hint := range res {
						aiAudioHints[id] = hint
						aiEnriched++
						for _, f := range req.Files {
							if f.ID == id && f.Blake3 != "" {
								_ = p.store.PutAICache(f.Blake3, "song", hint)
								break
							}
						}
					}
				}
			}
			if len(docInputs) > 0 {
				if res, err := p.ai.ClassifyDocuments(ctx, settings.ActiveProvider, apiKey, model, baseURL, docInputs); err == nil {
					for id, topic := range res {
						aiDocTopics[id] = topic
						aiEnriched++
						for _, f := range req.Files {
							if f.ID == id && f.Blake3 != "" {
								_ = p.store.PutAICache(f.Blake3, "doc", topic)
								break
							}
						}
					}
				}
			}
		}
	}

	usedPaths := make(map[string]struct{}, len(req.Files))
	moves := make([]types.PlannedMove, 0, len(req.Files))
	summary := make(map[string]int)
	var totalBytes uint64

	for _, f := range req.Files {
		var relDir string
		var audioInfo *types.AudioClassification
		var docTopic string

		switch f.Category {
		case types.CategoryAudio:
			var hint *ai.SongHintOutput
			if h, ok := aiAudioHints[f.ID]; ok {
				hint = &h
			}
			cls := ClassifySong(f, rules, hint)
			audioInfo = &cls
			relDir = buildAudioRelDir(cls, rules)
		case types.CategoryImage:
			relDir = buildImageRelDir(f)
		case types.CategoryVideo:
			relDir = buildVideoRelDir(f)
		case types.CategoryDocument:
			docTopic = aiDocTopics[f.ID]
			relDir = buildDocumentRelDir(f, docTopic)
		default:
			y, _ := resolveFileYearMonth(f)
			relDir = filepath.Join("Other", strconv.Itoa(y))
		}

		cleanName := sanitizePathSegment(f.Name)
		if cleanName == "" {
			cleanName = "unnamed"
		}
		if f.Category == types.CategoryAudio && rules.RenameSongsCleanly && audioInfo != nil {
			title := strings.TrimSpace(f.Title)
			if title != "" && audioInfo.Artist != "" && audioInfo.Artist != "Unknown Artist" {
				ext := filepath.Ext(cleanName)
				cleanName = sanitizePathSegment(fmt.Sprintf("%s - %s (%d)", audioInfo.Artist, title, audioInfo.ReleaseYear)) + ext
			}
		}
		candidateRel := filepath.Join(relDir, cleanName)
		candidateAbs := filepath.Join(req.DestinationDir, candidateRel)
		candidateAbs = deduplicateTargetPath(candidateAbs, usedPaths)
		usedPaths[strings.ToLower(candidateAbs)] = struct{}{}

		relFinal, err := filepath.Rel(req.DestinationDir, candidateAbs)
		if err != nil {
			relFinal = candidateRel
		}

		moves = append(moves, types.PlannedMove{
			FileID:              f.ID,
			SourcePath:          f.Path,
			DestinationPath:     candidateAbs,
			RelativeDestination: relFinal,
			Category:            f.Category,
			Size:                f.Size,
			Blake3:              f.Blake3,
			AudioInfo:           audioInfo,
			DocumentTopic:       docTopic,
		})
		summary[filepath.ToSlash(relDir)]++
		totalBytes += f.Size
	}

	return types.OrganizePlanResponse{
		DestinationDir:  req.DestinationDir,
		TotalFiles:      len(moves),
		TotalBytes:      totalBytes,
		AIEnriched:      aiEnriched,
		SummaryByFolder: summary,
		Moves:           moves,
	}, nil
}

// ClassifySong classifies a song by Era (Old Gen vs New Gen), Version, and Quality.
func ClassifySong(f types.ScannedFile, rules types.OrganizeRules, aiHint *ai.SongHintOutput) types.AudioClassification {
	year := f.ReleaseYear
	source := "metadata"
	if year < 1900 || year > 2035 {
		year = extractYearFromText(f.Name)
		source = "filename"
	}
	if (year < 1900 || year > 2035) && aiHint != nil && aiHint.ReleaseYear >= 1900 {
		year = aiHint.ReleaseYear
		source = "ai"
	}
	if year < 1900 || year > 2035 {
		year, _ = resolveFileYearMonth(f)
		source = "file_date"
	}

	era := "new_gen"
	eraLabel := rules.NewGenLabel
	if eraLabel == "" {
		eraLabel = fmt.Sprintf("New Gen (%d+)", rules.OldGenCutoffYear)
	}
	if year < rules.OldGenCutoffYear {
		era = "old_gen"
		eraLabel = rules.OldGenLabel
		if eraLabel == "" {
			eraLabel = fmt.Sprintf("Old Gen (Pre-%d)", rules.OldGenCutoffYear)
		}
	}

	decade := fmt.Sprintf("%ds", (year/10)*10)
	version := detectSongVersion(f.Name + " " + f.Title + " " + f.Album)
	if version == "Original" && aiHint != nil && aiHint.Version != "" {
		version = normalizeVersion(aiHint.Version)
	}

	qualityTier := classifyAudioQuality(f.Extension, f.BitrateKbps)
	artist := strings.TrimSpace(f.Artist)
	if artist == "" && aiHint != nil {
		artist = strings.TrimSpace(aiHint.Artist)
	}
	if artist == "" {
		artist = "Unknown Artist"
	}

	return types.AudioClassification{
		ReleaseYear: year,
		Era:         era,
		EraLabel:    sanitizePathSegment(eraLabel),
		Decade:      decade,
		Version:     version,
		QualityTier: qualityTier,
		Artist:      sanitizePathSegment(artist),
		Source:      source,
	}
}

func buildAudioRelDir(cls types.AudioClassification, rules types.OrganizeRules) string {
	parts := []string{"Audio"}
	if rules.SplitAudioByEra {
		parts = append(parts, cls.EraLabel)
		if rules.IncludeDecadeFolder {
			parts = append(parts, cls.Decade)
		}
	}
	if rules.SplitAudioByQuality {
		parts = append(parts, cls.QualityTier)
	}
	if rules.SplitAudioByVersion {
		parts = append(parts, cls.Version)
	}
	if rules.IncludeArtistFolder && cls.Artist != "" {
		parts = append(parts, cls.Artist)
	}
	return filepath.Join(parts...)
}

func buildImageRelDir(f types.ScannedFile) string {
	y, m := f.ExifYear, f.ExifMonth
	if y < 1970 || m < 1 || m > 12 {
		y, m = resolveFileYearMonth(f)
	}
	return filepath.Join("Images", strconv.Itoa(y), fmt.Sprintf("%02d", m))
}

func buildVideoRelDir(f types.ScannedFile) string {
	y, _ := resolveFileYearMonth(f)
	tier := "Standard"
	maxDim := f.Width
	if f.Height > maxDim {
		maxDim = f.Height
	}
	switch {
	case f.Height >= 2160 || f.Width >= 3840:
		tier = "4K_UHD"
	case f.Height >= 1080 || f.Width >= 1920:
		tier = "1080p_FHD"
	case f.Height >= 720 || f.Width >= 1280:
		tier = "720p_HD"
	case maxDim > 0:
		tier = "SD"
	}
	return filepath.Join("Videos", strconv.Itoa(y), tier)
}

func buildDocumentRelDir(f types.ScannedFile, topic string) string {
	y, _ := resolveFileYearMonth(f)
	cat := docCategoryByExt(f.Extension)
	if topic != "" {
		return filepath.Join("Documents", cat, sanitizePathSegment(topic), strconv.Itoa(y))
	}
	return filepath.Join("Documents", cat, strconv.Itoa(y))
}

func docCategoryByExt(ext string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "pdf":
		return "PDF"
	case "doc", "docx", "rtf", "odt":
		return "Word"
	case "xls", "xlsx", "csv", "ods":
		return "Spreadsheets"
	case "ppt", "pptx", "odp":
		return "Presentations"
	case "txt", "md", "log":
		return "Text_Notes"
	default:
		return "General"
	}
}

func classifyAudioQuality(ext string, bitrateKbps uint32) string {
	if isLosslessExt(ext) {
		return "Lossless"
	}
	if bitrateKbps >= 256 {
		return "High Quality Lossy"
	}
	if bitrateKbps > 0 {
		return "Standard Lossy"
	}
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "m4a", "aac", "opus":
		return "High Quality Lossy"
	default:
		return "Standard Lossy"
	}
}

func detectSongVersion(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "remaster"):
		return "Remaster"
	case strings.Contains(lower, "remix"), strings.Contains(lower, "rework"), strings.Contains(lower, "dj "):
		return "Remix"
	case strings.Contains(lower, "live"), strings.Contains(lower, "unplugged"), strings.Contains(lower, "concert"):
		return "Live"
	case strings.Contains(lower, "acoustic"):
		return "Acoustic"
	case strings.Contains(lower, "cover"):
		return "Cover"
	default:
		return "Original"
	}
}

func normalizeVersion(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "remaster", "remastered":
		return "Remaster"
	case "remix":
		return "Remix"
	case "live":
		return "Live"
	case "acoustic":
		return "Acoustic"
	case "cover":
		return "Cover"
	default:
		return "Original"
	}
}

func extractYearFromText(text string) int {
	m := yearPattern.FindStringSubmatch(text)
	if len(m) >= 2 {
		if y, err := strconv.Atoi(m[1]); err == nil {
			return y
		}
	}
	return 0
}

func resolveFileYearMonth(f types.ScannedFile) (int, int) {
	ts := f.ModifiedUnix
	if f.CreatedUnix > 0 && (ts == 0 || f.CreatedUnix < ts) {
		ts = f.CreatedUnix
	}
	if ts <= 0 {
		now := time.Now()
		return now.Year(), int(now.Month())
	}
	t := time.Unix(ts, 0).Local()
	return t.Year(), int(t.Month())
}

func sanitizePathSegment(s string) string {
	s = strings.TrimSpace(s)
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", "\"", "_",
		"/", "_", "\\", "_", "|", "_", "?", "_", "*", "_",
	)
	s = replacer.Replace(s)
	s = strings.TrimRight(s, ". ")
	return s
}

func deduplicateTargetPath(abs string, used map[string]struct{}) string {
	ext := filepath.Ext(abs)
	stem := strings.TrimSuffix(abs, ext)
	candidate := abs
	for i := 1; ; i++ {
		_, existsInPlan := used[strings.ToLower(candidate)]
		if !existsInPlan {
			return candidate
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
}
