package types

// MediaCategory represents the high-level classification of a scanned file.
type MediaCategory string

const (
	CategoryDocument MediaCategory = "document"
	CategoryImage    MediaCategory = "image"
	CategoryVideo    MediaCategory = "video"
	CategoryAudio    MediaCategory = "audio"
	CategoryOther    MediaCategory = "other"
)

// AIProvider identifies supported LLM backends for smart classification.
type AIProvider string

const (
	ProviderGemini    AIProvider = "gemini"
	ProviderGrok      AIProvider = "grok"
	ProviderNvidiaNIM AIProvider = "nvidia_nim"
)

// ProviderSecret stores the DPAPI-encrypted key and preferred model per provider.
type ProviderSecret struct {
	Provider     AIProvider `json:"provider"`
	EncryptedKey string     `json:"encrypted_key"`
	Model        string     `json:"model"`
	BaseURL      string     `json:"base_url,omitempty"`
	UpdatedAt    string     `json:"updated_at"`
}

// ProviderStatus is returned to the UI without exposing the raw API key.
type ProviderStatus struct {
	Provider  AIProvider `json:"provider"`
	HasKey    bool       `json:"has_key"`
	MaskedKey string     `json:"masked_key"`
	Model     string     `json:"model"`
	BaseURL   string     `json:"base_url,omitempty"`
	UpdatedAt string     `json:"updated_at,omitempty"`
}

// OrganizeRules controls how unique files are placed into the destination directory.
type OrganizeRules struct {
	OldGenCutoffYear    int    `json:"old_gen_cutoff_year"`
	SplitAudioByEra     bool   `json:"split_audio_by_era"`
	SplitAudioByQuality bool   `json:"split_audio_by_quality"`
	SplitAudioByVersion bool   `json:"split_audio_by_version"`
	IncludeDecadeFolder bool   `json:"include_decade_folder"`
	IncludeArtistFolder bool   `json:"include_artist_folder"`
	UseAIClassification bool   `json:"use_ai_classification"`
	PreferKeepLossless      bool     `json:"prefer_keep_lossless"`
	PreferKeepNewGen        bool     `json:"prefer_keep_new_gen"`
	RenameSongsCleanly      bool     `json:"rename_songs_cleanly"`
	CleanupEmptyFolders     bool     `json:"cleanup_empty_folders"`
	DefaultDeleteMode       string   `json:"default_delete_mode"` // "quarantine" | "recycle_bin" | "permanent"
	ExcludedFolders         []string `json:"excluded_folders,omitempty"`
	MinFileSizeBytes        uint64   `json:"min_file_size_bytes,omitempty"`
	QuarantineDir           string   `json:"quarantine_dir,omitempty"`
	QuarantineRetentionDays int      `json:"quarantine_retention_days,omitempty"`
	OldGenLabel             string   `json:"old_gen_label"`
	NewGenLabel             string   `json:"new_gen_label"`
}

// DefaultOrganizeRules returns sensible defaults for PureSort.
func DefaultOrganizeRules() OrganizeRules {
	return OrganizeRules{
		OldGenCutoffYear:        2010,
		SplitAudioByEra:         true,
		SplitAudioByQuality:     true,
		SplitAudioByVersion:     true,
		IncludeDecadeFolder:     false,
		IncludeArtistFolder:     true,
		UseAIClassification:     true,
		PreferKeepLossless:      true,
		PreferKeepNewGen:        false,
		RenameSongsCleanly:      false,
		CleanupEmptyFolders:     true,
		DefaultDeleteMode:       "quarantine",
		QuarantineRetentionDays: 30,
		OldGenLabel:             "Old Gen (Pre-2010)",
		NewGenLabel:             "New Gen (2010+)",
	}
}

// AppSettings represents persisted non-secret preferences + provider statuses.
type AppSettings struct {
	FirstSetupDone bool                          `json:"first_setup_done"`
	ActiveProvider AIProvider                    `json:"active_provider"`
	Providers      map[AIProvider]ProviderStatus `json:"providers"`
	Rules          OrganizeRules                 `json:"rules"`
}

// SaveSettingsRequest updates API keys and/or rules.
type SaveSettingsRequest struct {
	ActiveProvider *AIProvider    `json:"active_provider,omitempty"`
	Provider       *AIProvider    `json:"provider,omitempty"`
	APIKey         *string        `json:"api_key,omitempty"`
	Model          *string        `json:"model,omitempty"`
	BaseURL        *string        `json:"base_url,omitempty"`
	FirstSetupDone *bool          `json:"first_setup_done,omitempty"`
	Rules          *OrganizeRules `json:"rules,omitempty"`
}

// ScannedFile matches the Rust scanner's per-file metadata output.
type ScannedFile struct {
	ID            string        `json:"id"`
	Path          string        `json:"path"`
	Name          string        `json:"name"`
	Extension     string        `json:"extension"`
	Category      MediaCategory `json:"category"`
	Size          uint64        `json:"size"`
	ModifiedUnix  int64         `json:"modified_unix"`
	CreatedUnix   int64         `json:"created_unix"`
	Blake3        string        `json:"blake3"`
	PerceptualHex string        `json:"perceptual_hex,omitempty"`
	Width         uint32        `json:"width,omitempty"`
	Height        uint32        `json:"height,omitempty"`
	ExifYear      int           `json:"exif_year,omitempty"`
	ExifMonth     int           `json:"exif_month,omitempty"`
	DurationMs    uint64        `json:"duration_ms,omitempty"`
	BitrateKbps   uint32        `json:"bitrate_kbps,omitempty"`
	SampleRate    uint32        `json:"sample_rate,omitempty"`
	Title         string        `json:"title,omitempty"`
	Artist        string        `json:"artist,omitempty"`
	Album         string        `json:"album,omitempty"`
	ReleaseYear   int           `json:"release_year,omitempty"`
	Genre         string        `json:"genre,omitempty"`
}

// DuplicateGroup represents a set of exact or perceptually matched files.
type DuplicateGroup struct {
	GroupID      string        `json:"group_id"`
	MatchType    string        `json:"match_type"` // "exact" | "perceptual_image" | "smart_audio" | "smart_video"
	Similarity   float64       `json:"similarity"` // 0.0 - 100.0
	Category     MediaCategory `json:"category"`
	KeepFileID   string        `json:"keep_file_id"`
	KeepReason   string        `json:"keep_reason"`
	Files        []ScannedFile `json:"files"`
	ReclaimBytes uint64        `json:"reclaim_bytes"`
}

// RankDuplicatesRequest asks Go to assign KeepFileID and KeepReason per group.
type RankDuplicatesRequest struct {
	Groups []DuplicateGroup `json:"groups"`
	Rules  *OrganizeRules   `json:"rules,omitempty"`
}

// AudioClassification captures resolved Old Gen / New Gen + Version + Quality tags.
type AudioClassification struct {
	ReleaseYear int    `json:"release_year"`
	Era         string `json:"era"`          // "old_gen" | "new_gen"
	EraLabel    string `json:"era_label"`    // e.g. "Old Gen (Pre-2010)"
	Decade      string `json:"decade"`       // e.g. "1990s"
	Version     string `json:"version"`      // "Original" | "Remaster" | "Remix" | "Live" | "Acoustic"
	QualityTier string `json:"quality_tier"` // "Lossless" | "High Quality Lossy" | "Standard Lossy"
	Artist      string `json:"artist"`
	Source      string `json:"source"` // "metadata" | "filename" | "ai" | "file_date"
}

// PlannedMove describes one file's organized destination path.
type PlannedMove struct {
	FileID              string               `json:"file_id"`
	SourcePath          string               `json:"source_path"`
	DestinationPath     string               `json:"destination_path"`
	RelativeDestination string               `json:"relative_destination"`
	Category            MediaCategory        `json:"category"`
	Size                uint64               `json:"size"`
	Blake3              string               `json:"blake3"`
	AudioInfo           *AudioClassification `json:"audio_info,omitempty"`
	DocumentTopic       string               `json:"document_topic,omitempty"`
}

// OrganizePlanRequest creates a preview plan for remaining unique files.
type OrganizePlanRequest struct {
	DestinationDir string         `json:"destination_dir"`
	Files          []ScannedFile  `json:"files"`
	Rules          *OrganizeRules `json:"rules,omitempty"`
}

// OrganizePlanResponse returns the preview tree and move items.
type OrganizePlanResponse struct {
	DestinationDir  string         `json:"destination_dir"`
	TotalFiles      int            `json:"total_files"`
	TotalBytes      uint64         `json:"total_bytes"`
	AIEnriched      int            `json:"ai_enriched"`
	SummaryByFolder map[string]int `json:"summary_by_folder"`
	Moves           []PlannedMove  `json:"moves"`
}

// ExecuteMoveRequest runs the planned moves and records an undo batch.
type ExecuteMoveRequest struct {
	DestinationDir      string        `json:"destination_dir"`
	Moves               []PlannedMove `json:"moves"`
	CleanupEmptyFolders bool          `json:"cleanup_empty_folders"`
}

// ExecuteMoveResponse summarizes the move operation.
type ExecuteMoveResponse struct {
	BatchID     string   `json:"batch_id"`
	MovedCount  int      `json:"moved_count"`
	FailedCount int      `json:"failed_count"`
	MovedBytes  uint64   `json:"moved_bytes"`
	Errors      []string `json:"errors,omitempty"`
}

// MoveBatchSummary represents a historical organization run.
type MoveBatchSummary struct {
	BatchID        string `json:"batch_id"`
	CreatedAt      string `json:"created_at"`
	DestinationDir string `json:"destination_dir"`
	MovedCount     int    `json:"moved_count"`
	TotalBytes     uint64 `json:"total_bytes"`
	Undone         bool   `json:"undone"`
}

// UndoBatchResponse summarizes rolling back a batch.
type UndoBatchResponse struct {
	BatchID       string   `json:"batch_id"`
	RestoredCount int      `json:"restored_count"`
	FailedCount   int      `json:"failed_count"`
	Errors        []string `json:"errors,omitempty"`
}

// QuarantineInput describes a file to move into the safe Quarantine vault.
type QuarantineInput struct {
	OriginalPath string        `json:"original_path"`
	FileName     string        `json:"file_name"`
	Category     MediaCategory `json:"category"`
	Size         uint64        `json:"size"`
	Blake3       string        `json:"blake3"`
}

// QuarantineItem represents a file currently held in Quarantine.
type QuarantineItem struct {
	ID             string        `json:"id"`
	OriginalPath   string        `json:"original_path"`
	QuarantinePath string        `json:"quarantine_path"`
	FileName       string        `json:"file_name"`
	Category       MediaCategory `json:"category"`
	Size           uint64        `json:"size"`
	Blake3         string        `json:"blake3"`
	QuarantinedAt  string        `json:"quarantined_at"`
	Restored       bool          `json:"restored"`
}

// QuarantineActionResponse summarizes add/restore/purge results.
type QuarantineActionResponse struct {
	ProcessedCount int      `json:"processed_count"`
	FailedCount    int      `json:"failed_count"`
	TotalBytes     uint64   `json:"total_bytes"`
	Errors         []string `json:"errors,omitempty"`
}

// AutomationRule defines a watch-folder or scheduled cleanup/organization rule.
type AutomationRule struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	WatchPath       string `json:"watch_path"`
	IntervalMinutes int    `json:"interval_minutes"`
	Action          string `json:"action"` // "notify" | "quarantine_exact" | "organize"
	DestinationDir  string `json:"destination_dir,omitempty"`
	Enabled         bool   `json:"enabled"`
	LastRunAt       string `json:"last_run_at,omitempty"`
	LastSummary     string `json:"last_summary,omitempty"`
}

// OverviewStats summarizes workspace state for the Overview dashboard.
type OverviewStats struct {
	QuarantinedCount int    `json:"quarantined_count"`
	QuarantinedBytes uint64 `json:"quarantined_bytes"`
	ActiveRulesCount int    `json:"active_rules_count"`
	MoveBatchesCount int    `json:"move_batches_count"`
	TotalMovedFiles  int    `json:"total_moved_files"`
	TotalMovedBytes  uint64 `json:"total_moved_bytes"`
}
