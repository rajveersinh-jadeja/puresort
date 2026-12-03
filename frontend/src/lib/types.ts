export type MediaCategory = "document" | "image" | "video" | "audio" | "other";

export type AIProvider = "gemini" | "grok" | "nvidia_nim";

export interface ProviderStatus {
  provider: AIProvider;
  has_key: boolean;
  masked_key: string;
  model: string;
  base_url?: string;
  updated_at?: string;
}

export interface OrganizeRules {
  old_gen_cutoff_year: number;
  split_audio_by_era: boolean;
  split_audio_by_quality: boolean;
  split_audio_by_version: boolean;
  include_decade_folder: boolean;
  include_artist_folder: boolean;
  use_ai_classification: boolean;
  prefer_keep_lossless: boolean;
  prefer_keep_new_gen: boolean;
  old_gen_label: string;
  new_gen_label: string;
}

export interface AppSettings {
  first_setup_done: boolean;
  active_provider: AIProvider;
  providers: Record<AIProvider, ProviderStatus>;
  rules: OrganizeRules;
}

export interface SaveSettingsRequest {
  active_provider?: AIProvider;
  provider?: AIProvider;
  api_key?: string;
  model?: string;
  base_url?: string;
  first_setup_done?: boolean;
  rules?: OrganizeRules;
}

export interface ScanRequest {
  roots: string[];
  categories: MediaCategory[];
  enable_perceptual_images: boolean;
  enable_smart_audio: boolean;
  enable_smart_video: boolean;
  image_hamming_threshold?: number;
}

export interface ScannedFile {
  id: string;
  path: string;
  name: string;
  extension: string;
  category: MediaCategory;
  size: number;
  modified_unix: number;
  created_unix: number;
  blake3: string;
  perceptual_hex?: string;
  width?: number;
  height?: number;
  exif_year?: number;
  exif_month?: number;
  duration_ms?: number;
  bitrate_kbps?: number;
  sample_rate?: number;
  title?: string;
  artist?: string;
  album?: string;
  release_year?: number;
  genre?: string;
}

export interface DuplicateGroup {
  group_id: string;
  match_type: "exact" | "perceptual_image" | "smart_audio" | "smart_video" | string;
  similarity: number;
  category: MediaCategory;
  keep_file_id: string;
  keep_reason: string;
  files: ScannedFile[];
  reclaim_bytes: number;
}

export interface ScanProgressEvent {
  stage: string;
  message: string;
  scanned_files: number;
  total_files: number;
  duplicates_found: number;
}

export interface ScanResult {
  total_files: number;
  total_bytes: number;
  duplicate_groups: DuplicateGroup[];
  all_files: ScannedFile[];
  total_reclaimable_bytes: number;
  duration_ms: number;
}

export interface DeleteResult {
  deleted_paths: string[];
  failed: { path: string; error: string }[];
  reclaimed_bytes: number;
}

export interface AudioClassification {
  release_year: number;
  era: string;
  era_label: string;
  decade: string;
  version: string;
  quality_tier: string;
  artist: string;
  source: string;
}

export interface PlannedMove {
  file_id: string;
  source_path: string;
  destination_path: string;
  relative_destination: string;
  category: MediaCategory;
  size: number;
  blake3: string;
  audio_info?: AudioClassification;
  document_topic?: string;
}

export interface OrganizePlanResponse {
  destination_dir: string;
  total_files: number;
  total_bytes: number;
  ai_enriched: number;
  summary_by_folder: Record<string, number>;
  moves: PlannedMove[];
}

export interface ExecuteMoveResponse {
  batch_id: string;
  moved_count: number;
  failed_count: number;
  moved_bytes: number;
  errors?: string[];
}

export interface MoveBatchSummary {
  batch_id: string;
  created_at: string;
  destination_dir: string;
  moved_count: number;
  total_bytes: number;
  undone: boolean;
}

export interface UndoBatchResponse {
  batch_id: string;
  restored_count: number;
  failed_count: number;
  errors?: string[];
}
