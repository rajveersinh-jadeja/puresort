use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq, Hash)]
#[serde(rename_all = "snake_case")]
pub enum MediaCategory {
    Document,
    Image,
    Video,
    Audio,
    Other,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ScanRequest {
    pub roots: Vec<String>,
    pub categories: Vec<MediaCategory>,
    pub enable_perceptual_images: bool,
    pub enable_smart_audio: bool,
    pub enable_smart_video: bool,
    pub image_hamming_threshold: Option<u32>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ScannedFile {
    pub id: String,
    pub path: String,
    pub name: String,
    pub extension: String,
    pub category: MediaCategory,
    pub size: u64,
    pub modified_unix: i64,
    pub created_unix: i64,
    pub blake3: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub perceptual_hex: Option<String>,
    #[serde(default)]
    pub width: u32,
    #[serde(default)]
    pub height: u32,
    #[serde(default)]
    pub exif_year: i32,
    #[serde(default)]
    pub exif_month: i32,
    #[serde(default)]
    pub duration_ms: u64,
    #[serde(default)]
    pub bitrate_kbps: u32,
    #[serde(default)]
    pub sample_rate: u32,
    #[serde(default)]
    pub title: String,
    #[serde(default)]
    pub artist: String,
    #[serde(default)]
    pub album: String,
    #[serde(default)]
    pub release_year: i32,
    #[serde(default)]
    pub genre: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DuplicateGroup {
    pub group_id: String,
    pub match_type: String,
    pub similarity: f64,
    pub category: MediaCategory,
    pub keep_file_id: String,
    pub keep_reason: String,
    pub files: Vec<ScannedFile>,
    pub reclaim_bytes: u64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ScanProgressEvent {
    pub stage: String,
    pub message: String,
    pub scanned_files: usize,
    pub total_files: usize,
    pub duplicates_found: usize,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ScanResult {
    pub total_files: usize,
    pub total_bytes: u64,
    pub duplicate_groups: Vec<DuplicateGroup>,
    pub all_files: Vec<ScannedFile>,
    pub total_reclaimable_bytes: u64,
    pub duration_ms: u128,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DeleteRequest {
    pub paths: Vec<String>,
    pub permanent: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DeleteResult {
    pub deleted_paths: Vec<String>,
    pub failed: Vec<DeleteFailure>,
    pub reclaimed_bytes: u64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct DeleteFailure {
    pub path: String,
    pub error: String,
}
