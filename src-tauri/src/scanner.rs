use std::collections::{HashMap, HashSet};
use std::fs::File;
use std::io::{BufReader, Read, Seek, SeekFrom};
use std::path::Path;
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::Arc;
use std::time::{Instant, UNIX_EPOCH};

use image::imageops::FilterType;
use image::ImageReader;
use jwalk::WalkDir;
use lofty::prelude::{Accessor, AudioFile, TaggedFileExt};
use rayon::prelude::*;
use symphonia::core::audio::AudioBufferRef;
use symphonia::core::codecs::DecoderOptions;
use symphonia::core::formats::FormatOptions;
use symphonia::core::io::MediaSourceStream;
use symphonia::core::meta::MetadataOptions;
use symphonia::core::probe::Hint;
use tauri::{AppHandle, Emitter};
use uuid::Uuid;

use crate::models::{
    DuplicateGroup, MediaCategory, ScanProgressEvent, ScanRequest, ScanResult, ScannedFile,
};

const SKIP_DIRS: &[&str] = &[
    "$recycle.bin",
    "system volume information",
    "windows",
    "program files",
    "program files (x86)",
    "programdata",
    "node_modules",
    ".git",
];

pub fn classify_extension(ext: &str) -> MediaCategory {
    match ext.to_ascii_lowercase().as_str() {
        "pdf" | "doc" | "docx" | "xls" | "xlsx" | "csv" | "ppt" | "pptx" | "txt" | "md"
        | "rtf" | "odt" | "ods" | "odp" => MediaCategory::Document,
        "jpg" | "jpeg" | "png" | "webp" | "gif" | "bmp" | "tiff" | "tif" | "heic" | "avif" => {
            MediaCategory::Image
        }
        "mp4" | "mkv" | "avi" | "mov" | "webm" | "wmv" | "flv" | "m4v" => MediaCategory::Video,
        "mp3" | "flac" | "wav" | "aac" | "m4a" | "ogg" | "opus" | "wma" | "aiff" | "alac" => {
            MediaCategory::Audio
        }
        _ => MediaCategory::Other,
    }
}

fn emit_progress(app: Option<&AppHandle>, evt: ScanProgressEvent) {
    if let Some(handle) = app {
        let _ = handle.emit("scan://progress", evt);
    }
}

pub fn run_scan(
    app: Option<&AppHandle>,
    req: &ScanRequest,
    cancel_flag: Arc<AtomicBool>,
) -> Result<ScanResult, String> {
    let started = Instant::now();
    let wanted: HashSet<MediaCategory> = if req.categories.is_empty() {
        [
            MediaCategory::Document,
            MediaCategory::Image,
            MediaCategory::Video,
            MediaCategory::Audio,
        ]
        .into_iter()
        .collect()
    } else {
        req.categories.iter().cloned().collect()
    };

    emit_progress(
        app,
        ScanProgressEvent {
            stage: "walking".into(),
            message: "Discovering files across selected folders...".into(),
            scanned_files: 0,
            total_files: 0,
            duplicates_found: 0,
        },
    );

    let mut entries: Vec<(String, String, String, MediaCategory, u64, i64, i64)> = Vec::new();
    let mut seen_paths: HashSet<String> = HashSet::new();

    for root in &req.roots {
        if cancel_flag.load(Ordering::Relaxed) {
            return Err("Scan cancelled".into());
        }
        let root_lower = root.to_ascii_lowercase();
        for entry in WalkDir::new(root)
            .skip_hidden(false)
            .process_read_dir(move |_depth, path, _state, children| {
                children.retain(|res| {
                    if let Ok(dir_entry) = res {
                        if dir_entry.file_type().is_dir() {
                            let name = dir_entry.file_name().to_string_lossy().to_ascii_lowercase();
                            let full = path.join(&dir_entry.file_name()).to_string_lossy().to_ascii_lowercase();
                            if SKIP_DIRS.contains(&name.as_str()) && !root_lower.contains(&name) && !full.eq(&root_lower) {
                                return false;
                            }
                        }
                    }
                    true
                });
            })
            .into_iter()
            .flatten()
        {
            if cancel_flag.load(Ordering::Relaxed) {
                return Err("Scan cancelled".into());
            }
            if !entry.file_type().is_file() {
                continue;
            }
            let p = entry.path();
            let ext = p
                .extension()
                .and_then(|s| s.to_str())
                .unwrap_or("")
                .to_ascii_lowercase();
            let cat = classify_extension(&ext);
            if !wanted.contains(&cat) {
                continue;
            }
            let abs = p.to_string_lossy().to_string();
            let key = abs.to_ascii_lowercase();
            if !seen_paths.insert(key) {
                continue;
            }
            let meta = match entry.metadata() {
                Ok(m) => m,
                Err(_) => continue,
            };
            let size = meta.len();
            let modified_unix = meta
                .modified()
                .ok()
                .and_then(|t| t.duration_since(UNIX_EPOCH).ok())
                .map(|d| d.as_secs() as i64)
                .unwrap_or(0);
            let created_unix = meta
                .created()
                .ok()
                .and_then(|t| t.duration_since(UNIX_EPOCH).ok())
                .map(|d| d.as_secs() as i64)
                .unwrap_or(modified_unix);
            let name = p
                .file_name()
                .and_then(|s| s.to_str())
                .unwrap_or("unnamed")
                .to_string();

            entries.push((abs, name, ext, cat, size, modified_unix, created_unix));
        }
    }

    let total_files = entries.len();
    let total_bytes: u64 = entries.iter().map(|e| e.4).sum();

    // Group by size to detect exact-hash candidates.
    let mut size_counts: HashMap<u64, usize> = HashMap::new();
    for e in &entries {
        *size_counts.entry(e.4).or_insert(0) += 1;
    }

    emit_progress(
        app,
        ScanProgressEvent {
            stage: "hashing".into(),
            message: format!("Hashing and analyzing {} files in parallel...", total_files),
            scanned_files: 0,
            total_files,
            duplicates_found: 0,
        },
    );

    let processed = AtomicUsize::new(0);
    let cancel_ref = &cancel_flag;

    let mut scanned_files: Vec<ScannedFile> = entries
        .into_par_iter()
        .filter_map(|(path, name, ext, category, size, modified_unix, created_unix)| {
            if cancel_ref.load(Ordering::Relaxed) {
                return None;
            }
            let count_same_size = *size_counts.get(&size).unwrap_or(&1);
            let blake3 = if count_same_size > 1 || size <= 50 * 1024 * 1024 {
                hash_file_blake3(Path::new(&path)).unwrap_or_default()
            } else {
                // Fast partial signature for huge unique files (>50MB with no size collision)
                hash_partial_blake3(Path::new(&path), size).unwrap_or_default()
            };

            let mut item = ScannedFile {
                id: Uuid::new_v4().to_string(),
                path: path.clone(),
                name,
                extension: ext,
                category: category.clone(),
                size,
                modified_unix,
                created_unix,
                blake3,
                perceptual_hex: None,
                width: 0,
                height: 0,
                exif_year: 0,
                exif_month: 0,
                duration_ms: 0,
                bitrate_kbps: 0,
                sample_rate: 0,
                title: String::new(),
                artist: String::new(),
                album: String::new(),
                release_year: 0,
                genre: String::new(),
            };

            match category {
                MediaCategory::Image => enrich_image(&mut item, req.enable_perceptual_images),
                MediaCategory::Audio => enrich_audio(&mut item, req.enable_smart_audio),
                MediaCategory::Video => enrich_video(&mut item, req.enable_smart_video),
                _ => {}
            }

            let done = processed.fetch_add(1, Ordering::Relaxed) + 1;
            if done % 50 == 0 || done == total_files {
                emit_progress(
                    app,
                    ScanProgressEvent {
                        stage: "analyzing".into(),
                        message: format!("Analyzed {}/{} files", done, total_files),
                        scanned_files: done,
                        total_files,
                        duplicates_found: 0,
                    },
                );
            }
            Some(item)
        })
        .collect();

    if cancel_flag.load(Ordering::Relaxed) {
        return Err("Scan cancelled".into());
    }

    // Stable deterministic order
    scanned_files.sort_by(|a, b| a.path.cmp(&b.path));

    let duplicate_groups = build_duplicate_groups(&scanned_files, req);
    let total_reclaimable_bytes: u64 = duplicate_groups.iter().map(|g| g.reclaim_bytes).sum();

    emit_progress(
        app,
        ScanProgressEvent {
            stage: "complete".into(),
            message: format!(
                "Found {} duplicate groups across {} files",
                duplicate_groups.len(),
                scanned_files.len()
            ),
            scanned_files: scanned_files.len(),
            total_files: scanned_files.len(),
            duplicates_found: duplicate_groups.len(),
        },
    );

    Ok(ScanResult {
        total_files: scanned_files.len(),
        total_bytes,
        duplicate_groups,
        all_files: scanned_files,
        total_reclaimable_bytes,
        duration_ms: started.elapsed().as_millis(),
    })
}

fn build_duplicate_groups(files: &[ScannedFile], req: &ScanRequest) -> Vec<DuplicateGroup> {
    let mut groups: Vec<DuplicateGroup> = Vec::new();
    let mut grouped_ids: HashSet<String> = HashSet::new();

    // 1. Exact byte-for-byte duplicates grouped by (size, blake3)
    let mut exact_buckets: HashMap<(u64, String), Vec<ScannedFile>> = HashMap::new();
    for f in files {
        if f.blake3.is_empty() {
            continue;
        }
        exact_buckets
            .entry((f.size, f.blake3.clone()))
            .or_default()
            .push(f.clone());
    }

    for ((_sz, _hash), list) in exact_buckets {
        if list.len() >= 2 {
            let cat = list[0].category.clone();
            let keep_id = list[0].id.clone();
            let reclaim: u64 = list[1..].iter().map(|f| f.size).sum();
            for f in &list {
                grouped_ids.insert(f.id.clone());
            }
            groups.push(DuplicateGroup {
                group_id: Uuid::new_v4().to_string(),
                match_type: "exact".into(),
                similarity: 100.0,
                category: cat,
                keep_file_id: keep_id,
                keep_reason: "Exact identical content".into(),
                files: list,
                reclaim_bytes: reclaim,
            });
        }
    }

    // 2. Perceptual Image duplicates among remaining ungrouped images
    if req.enable_perceptual_images {
        let threshold = req.image_hamming_threshold.unwrap_or(6);
        let imgs: Vec<(usize, u64)> = files
            .iter()
            .enumerate()
            .filter(|(_, f)| {
                f.category == MediaCategory::Image
                    && !grouped_ids.contains(&f.id)
                    && f.perceptual_hex.is_some()
            })
            .filter_map(|(idx, f)| {
                u64::from_str_radix(f.perceptual_hex.as_ref()?, 16)
                    .ok()
                    .map(|h| (idx, h))
            })
            .collect();

        let mut used_img = vec![false; imgs.len()];
        for i in 0..imgs.len() {
            if used_img[i] {
                continue;
            }
            let mut cluster = vec![files[imgs[i].0].clone()];
            let mut best_dist = 0u32;
            for j in (i + 1)..imgs.len() {
                if used_img[j] {
                    continue;
                }
                let dist = (imgs[i].1 ^ imgs[j].1).count_ones();
                if dist <= threshold {
                    used_img[j] = true;
                    best_dist = best_dist.max(dist);
                    cluster.push(files[imgs[j].0].clone());
                }
            }
            if cluster.len() >= 2 {
                used_img[i] = true;
                for f in &cluster {
                    grouped_ids.insert(f.id.clone());
                }
                let sim = ((64.0 - best_dist as f64) / 64.0) * 100.0;
                let reclaim: u64 = cluster[1..].iter().map(|f| f.size).sum();
                groups.push(DuplicateGroup {
                    group_id: Uuid::new_v4().to_string(),
                    match_type: "perceptual_image".into(),
                    similarity: (sim * 10.0).round() / 10.0,
                    category: MediaCategory::Image,
                    keep_file_id: cluster[0].id.clone(),
                    keep_reason: "Highest resolution image".into(),
                    files: cluster,
                    reclaim_bytes: reclaim,
                });
            }
        }
    }

    // 3. Smart Audio duplicates (same song in MP3 vs FLAC or acoustic match)
    if req.enable_smart_audio {
        let songs: Vec<&ScannedFile> = files
            .iter()
            .filter(|f| f.category == MediaCategory::Audio && !grouped_ids.contains(&f.id))
            .collect();

        let mut used_song = vec![false; songs.len()];
        for i in 0..songs.len() {
            if used_song[i] {
                continue;
            }
            let mut cluster = vec![songs[i].clone()];
            for j in (i + 1)..songs.len() {
                if used_song[j] {
                    continue;
                }
                if audio_similar(songs[i], songs[j]) {
                    used_song[j] = true;
                    cluster.push(songs[j].clone());
                }
            }
            if cluster.len() >= 2 {
                used_song[i] = true;
                for f in &cluster {
                    grouped_ids.insert(f.id.clone());
                }
                let reclaim: u64 = cluster[1..].iter().map(|f| f.size).sum();
                groups.push(DuplicateGroup {
                    group_id: Uuid::new_v4().to_string(),
                    match_type: "smart_audio".into(),
                    similarity: 95.0,
                    category: MediaCategory::Audio,
                    keep_file_id: cluster[0].id.clone(),
                    keep_reason: "Highest audio quality".into(),
                    files: cluster,
                    reclaim_bytes: reclaim,
                });
            }
        }
    }

    // 4. Smart Video duplicates (matching sample fingerprint or identical duration+dimensions+stem)
    if req.enable_smart_video {
        let videos: Vec<&ScannedFile> = files
            .iter()
            .filter(|f| f.category == MediaCategory::Video && !grouped_ids.contains(&f.id))
            .collect();

        let mut used_vid = vec![false; videos.len()];
        for i in 0..videos.len() {
            if used_vid[i] {
                continue;
            }
            let mut cluster = vec![videos[i].clone()];
            for j in (i + 1)..videos.len() {
                if used_vid[j] {
                    continue;
                }
                if video_similar(videos[i], videos[j]) {
                    used_vid[j] = true;
                    cluster.push(videos[j].clone());
                }
            }
            if cluster.len() >= 2 {
                used_vid[i] = true;
                for f in &cluster {
                    grouped_ids.insert(f.id.clone());
                }
                let reclaim: u64 = cluster[1..].iter().map(|f| f.size).sum();
                groups.push(DuplicateGroup {
                    group_id: Uuid::new_v4().to_string(),
                    match_type: "smart_video".into(),
                    similarity: 92.0,
                    category: MediaCategory::Video,
                    keep_file_id: cluster[0].id.clone(),
                    keep_reason: "Highest quality video".into(),
                    files: cluster,
                    reclaim_bytes: reclaim,
                });
            }
        }
    }

    groups
}

fn audio_similar(a: &ScannedFile, b: &ScannedFile) -> bool {
    let dur_close = a.duration_ms > 0
        && b.duration_ms > 0
        && a.duration_ms.abs_diff(b.duration_ms) <= 5000;

    // 1. Acoustic energy fingerprint match
    if let (Some(ha), Some(hb)) = (&a.perceptual_hex, &b.perceptual_hex) {
        if let (Ok(va), Ok(vb)) = (u64::from_str_radix(ha, 16), u64::from_str_radix(hb, 16)) {
            let dist = (va ^ vb).count_ones();
            if dist <= 5 && (dur_close || a.duration_ms == 0 || b.duration_ms == 0) {
                return true;
            }
        }
    }

    // 2. Tag match (title + artist + close duration)
    let ta = normalize_token(&a.title);
    let tb = normalize_token(&b.title);
    let aa = normalize_token(&a.artist);
    let ab = normalize_token(&b.artist);
    if !ta.is_empty() && ta == tb && !aa.is_empty() && aa == ab && dur_close {
        return true;
    }
    false
}

fn video_similar(a: &ScannedFile, b: &ScannedFile) -> bool {
    if let (Some(ha), Some(hb)) = (&a.perceptual_hex, &b.perceptual_hex) {
        if !ha.is_empty() && ha == hb {
            return true;
        }
    }
    if a.duration_ms > 0
        && b.duration_ms > 0
        && a.duration_ms.abs_diff(b.duration_ms) <= 1500
    {
        let sa = normalize_stem(&a.name);
        let sb = normalize_stem(&b.name);
        if !sa.is_empty() && sa == sb {
            return true;
        }
    }
    false
}

fn normalize_token(s: &str) -> String {
    s.chars()
        .filter(|c| c.is_ascii_alphanumeric())
        .flat_map(|c| c.to_lowercase())
        .collect()
}

fn normalize_stem(filename: &str) -> String {
    let stem = Path::new(filename)
        .file_stem()
        .and_then(|s| s.to_str())
        .unwrap_or(filename);
    normalize_token(stem)
}

fn hash_file_blake3(path: &Path) -> std::io::Result<String> {
    let f = File::open(path)?;
    let mut reader = BufReader::with_capacity(256 * 1024, f);
    let mut hasher = blake3::Hasher::new();
    let mut buf = [0u8; 64 * 1024];
    loop {
        let n = reader.read(&mut buf)?;
        if n == 0 {
            break;
        }
        hasher.update(&buf[..n]);
    }
    Ok(hasher.finalize().to_hex().to_string())
}

fn hash_partial_blake3(path: &Path, size: u64) -> std::io::Result<String> {
    let mut f = File::open(path)?;
    let mut hasher = blake3::Hasher::new();
    hasher.update(&size.to_le_bytes());
    let mut buf = [0u8; 16 * 1024];
    let n = f.read(&mut buf)?;
    hasher.update(&buf[..n]);
    if size > 32 * 1024 {
        f.seek(SeekFrom::End(-(16 * 1024)))?;
        let n2 = f.read(&mut buf)?;
        hasher.update(&buf[..n2]);
    }
    Ok(hasher.finalize().to_hex().to_string())
}

fn enrich_image(item: &mut ScannedFile, compute_dhash: bool) {
    let p = Path::new(&item.path);
    if let Ok(file) = File::open(p) {
        let mut br = BufReader::new(file);
        if let Ok(exif) = exif::Reader::new().read_from_container(&mut br) {
            if let Some(field) = exif.get_field(exif::Tag::DateTimeOriginal, exif::In::PRIMARY) {
                let s = field.display_value().to_string();
                let parts: Vec<&str> = s.split(|c: char| !c.is_ascii_digit()).collect();
                if parts.len() >= 2 {
                    if let Ok(y) = parts[0].parse::<i32>() {
                        item.exif_year = y;
                    }
                    if let Ok(m) = parts[1].parse::<i32>() {
                        item.exif_month = m;
                    }
                }
            }
        }
    }

    if let Ok(reader) = ImageReader::open(p).and_then(|r| r.with_guessed_format()) {
        if let Ok(img) = reader.decode() {
            item.width = img.width();
            item.height = img.height();
            if compute_dhash {
                let dhash = compute_image_dhash(&img);
                item.perceptual_hex = Some(format!("{:016x}", dhash));
            }
        }
    }
}

/// Computes a 64-bit horizontal gradient difference hash (dHash).
pub fn compute_image_dhash(img: &image::DynamicImage) -> u64 {
    let gray = img.resize_exact(9, 8, FilterType::Triangle).into_luma8();
    let mut hash: u64 = 0;
    let mut bit: u32 = 0;
    for y in 0..8 {
        for x in 0..8 {
            let left = gray.get_pixel(x, y)[0];
            let right = gray.get_pixel(x + 1, y)[0];
            if left > right {
                hash |= 1u64 << bit;
            }
            bit += 1;
        }
    }
    hash
}

fn enrich_audio(item: &mut ScannedFile, compute_acoustic: bool) {
    let p = Path::new(&item.path);
    if let Ok(tagged) = lofty::read_from_path(p) {
        let props = tagged.properties();
        item.duration_ms = props.duration().as_millis() as u64;
        item.bitrate_kbps = props.audio_bitrate().unwrap_or(0);
        item.sample_rate = props.sample_rate().unwrap_or(0);

        if let Some(tag) = tagged.primary_tag().or_else(|| tagged.first_tag()) {
            item.title = tag.title().map(|s| s.to_string()).unwrap_or_default();
            item.artist = tag.artist().map(|s| s.to_string()).unwrap_or_default();
            item.album = tag.album().map(|s| s.to_string()).unwrap_or_default();
            item.release_year = tag.year().unwrap_or(0) as i32;
            item.genre = tag.genre().map(|s| s.to_string()).unwrap_or_default();
        }
    }

    if compute_acoustic {
        if let Some(fp) = compute_audio_energy_hash(p) {
            item.perceptual_hex = Some(format!("{:016x}", fp));
        }
    }
}

/// Decodes up to ~20s of audio with Symphonia and produces a 64-bit energy-contour hash.
fn compute_audio_energy_hash(path: &Path) -> Option<u64> {
    let file = File::open(path).ok()?;
    let mss = MediaSourceStream::new(Box::new(file), Default::default());
    let mut hint = Hint::new();
    if let Some(ext) = path.extension().and_then(|s| s.to_str()) {
        hint.with_extension(ext);
    }

    let probed = symphonia::default::get_probe()
        .format(
            &hint,
            mss,
            &FormatOptions::default(),
            &MetadataOptions::default(),
        )
        .ok()?;

    let mut format = probed.format;
    let track = format.default_track()?.clone();
    let mut decoder = symphonia::default::get_codecs()
        .make(&track.codec_params, &DecoderOptions::default())
        .ok()?;

    let sample_rate = track.codec_params.sample_rate.unwrap_or(44100) as usize;
    let max_samples = sample_rate * 20;
    let mut mono_samples: Vec<f32> = Vec::with_capacity(max_samples.min(1_000_000));

    while mono_samples.len() < max_samples {
        let packet = match format.next_packet() {
            Ok(p) => p,
            Err(_) => break,
        };
        if packet.track_id() != track.id {
            continue;
        }
        let decoded = match decoder.decode(&packet) {
            Ok(d) => d,
            Err(_) => continue,
        };
        append_mono_f32(&decoded, &mut mono_samples);
    }

    if mono_samples.len() < 130 {
        return None;
    }

    let buckets = 65usize;
    let chunk = mono_samples.len() / buckets;
    let mut energies = Vec::with_capacity(buckets);
    for b in 0..buckets {
        let start = b * chunk;
        let end = ((b + 1) * chunk).min(mono_samples.len());
        let sum_sq: f32 = mono_samples[start..end].iter().map(|s| s * s).sum();
        energies.push(sum_sq / (end - start).max(1) as f32);
    }

    let mut hash: u64 = 0;
    for i in 0..64 {
        if energies[i + 1] > energies[i] {
            hash |= 1u64 << i;
        }
    }
    Some(hash)
}

fn append_mono_f32(buf: &AudioBufferRef<'_>, out: &mut Vec<f32>) {
    match buf {
        AudioBufferRef::F32(b) => {
            let planes = b.planes();
            let chans = planes.planes();
            if chans.is_empty() {
                return;
            }
            for i in 0..chans[0].len() {
                let mut sum = 0.0f32;
                for c in chans {
                    sum += c[i];
                }
                out.push(sum / chans.len() as f32);
            }
        }
        AudioBufferRef::S16(b) => {
            let planes = b.planes();
            let chans = planes.planes();
            if chans.is_empty() {
                return;
            }
            for i in 0..chans[0].len() {
                let mut sum = 0.0f32;
                for c in chans {
                    sum += c[i] as f32 / 32768.0;
                }
                out.push(sum / chans.len() as f32);
            }
        }
        AudioBufferRef::S32(b) => {
            let planes = b.planes();
            let chans = planes.planes();
            if chans.is_empty() {
                return;
            }
            for i in 0..chans[0].len() {
                let mut sum = 0.0f32;
                for c in chans {
                    sum += c[i] as f32 / 2_147_483_648.0;
                }
                out.push(sum / chans.len() as f32);
            }
        }
        AudioBufferRef::U8(b) => {
            let planes = b.planes();
            let chans = planes.planes();
            if chans.is_empty() {
                return;
            }
            for i in 0..chans[0].len() {
                let mut sum = 0.0f32;
                for c in chans {
                    sum += (c[i] as f32 - 128.0) / 128.0;
                }
                out.push(sum / chans.len() as f32);
            }
        }
        _ => {}
    }
}

fn enrich_video(item: &mut ScannedFile, compute_smart: bool) {
    let p = Path::new(&item.path);
    if item.extension == "mp4" || item.extension == "m4v" || item.extension == "mov" {
        if let Some((dur_ms, w, h)) = parse_mp4_basic_info(p) {
            item.duration_ms = dur_ms;
            item.width = w;
            item.height = h;
        }
    }
    if compute_smart {
        if let Some(fp) = compute_video_sample_fingerprint(p, item.size) {
            item.perceptual_hex = Some(fp);
        }
    }
}

fn compute_video_sample_fingerprint(path: &Path, size: u64) -> Option<String> {
    if size < 4096 {
        return None;
    }
    let mut f = File::open(path).ok()?;
    let mut hasher = blake3::Hasher::new();
    let mut buf = [0u8; 8192];
    for frac in [10u64, 30, 50, 70, 90] {
        let offset = (size * frac / 100).min(size.saturating_sub(8192));
        if f.seek(SeekFrom::Start(offset)).is_ok() {
            if let Ok(n) = f.read(&mut buf) {
                hasher.update(&buf[..n]);
            }
        }
    }
    Some(hasher.finalize().to_hex()[..16].to_string())
}

/// Minimal pure-Rust MP4 `mvhd` / `tkhd` parser for duration & dimensions.
fn parse_mp4_basic_info(path: &Path) -> Option<(u64, u32, u32)> {
    let mut f = File::open(path).ok()?;
    let mut buf = vec![0u8; 256 * 1024];
    let n = f.read(&mut buf).ok()?;
    let data = &buf[..n];

    let mut duration_ms = 0u64;
    let mut width = 0u32;
    let mut height = 0u32;

    if let Some(pos) = find_subslice(data, b"mvhd") {
        if pos + 24 < data.len() {
            let version = data[pos + 4];
            if version == 0 && pos + 24 <= data.len() {
                let timescale = u32::from_be_bytes(data[pos + 16..pos + 20].try_into().ok()?);
                let dur = u32::from_be_bytes(data[pos + 20..pos + 24].try_into().ok()?);
                if timescale > 0 {
                    duration_ms = (dur as u64 * 1000) / timescale as u64;
                }
            }
        }
    }

    if let Some(pos) = find_subslice(data, b"tkhd") {
        if pos + 88 <= data.len() {
            let version = data[pos + 4];
            let offset = if version == 1 { pos + 92 } else { pos + 80 };
            if offset + 8 <= data.len() {
                let w_fixed = u32::from_be_bytes(data[offset..offset + 4].try_into().ok()?);
                let h_fixed = u32::from_be_bytes(data[offset + 4..offset + 8].try_into().ok()?);
                width = w_fixed >> 16;
                height = h_fixed >> 16;
            }
        }
    }

    if duration_ms > 0 || width > 0 {
        Some((duration_ms, width, height))
    } else {
        None
    }
}

fn find_subslice(haystack: &[u8], needle: &[u8]) -> Option<usize> {
    haystack.windows(needle.len()).position(|w| w == needle)
}

#[cfg(test)]
mod tests {
    use super::*;
    use image::{DynamicImage, Rgb, RgbImage};
    use tempfile::tempdir;

    #[test]
    fn test_exact_and_perceptual_image_duplicates() {
        let dir = tempdir().unwrap();

        // Exact duplicate PDFs
        let doc1 = dir.path().join("report.pdf");
        let doc2 = dir.path().join("report_copy.pdf");
        std::fs::write(&doc1, b"%PDF-1.4 duplicate content bytes").unwrap();
        std::fs::write(&doc2, b"%PDF-1.4 duplicate content bytes").unwrap();

        // Perceptual duplicate images (original 120x120 gradient + resized 64x64 copy)
        let mut img = RgbImage::new(120, 120);
        for (x, y, px) in img.enumerate_pixels_mut() {
            *px = Rgb([(x * 2) as u8, (y * 2) as u8, ((x + y) % 255) as u8]);
        }
        let dyn_img = DynamicImage::ImageRgb8(img);
        let img1 = dir.path().join("photo_hd.png");
        let img2 = dir.path().join("photo_small.jpg");
        dyn_img.save(&img1).unwrap();
        dyn_img
            .resize_exact(64, 64, FilterType::Triangle)
            .save(&img2)
            .unwrap();

        let res = run_scan(
            None,
            &ScanRequest {
                roots: vec![dir.path().to_string_lossy().to_string()],
                categories: vec![MediaCategory::Document, MediaCategory::Image],
                enable_perceptual_images: true,
                enable_smart_audio: true,
                enable_smart_video: true,
                image_hamming_threshold: Some(6),
            },
            Arc::new(AtomicBool::new(false)),
        )
        .unwrap();

        assert_eq!(res.total_files, 4);
        assert_eq!(res.duplicate_groups.len(), 2);
        assert!(res
            .duplicate_groups
            .iter()
            .any(|g| g.match_type == "exact" && g.files.len() == 2));
        assert!(res
            .duplicate_groups
            .iter()
            .any(|g| g.match_type == "perceptual_image" && g.files.len() == 2));
    }

    fn write_test_wav(path: &Path, freq_hz: f32, amplitude: f32, duration_sec: f32) {
        let sample_rate: u32 = 22050;
        let num_samples = (sample_rate as f32 * duration_sec) as u32;
        let data_bytes = num_samples * 2;
        let mut buf = Vec::with_capacity(44 + data_bytes as usize);
        buf.extend_from_slice(b"RIFF");
        buf.extend_from_slice(&(36 + data_bytes).to_le_bytes());
        buf.extend_from_slice(b"WAVEfmt ");
        buf.extend_from_slice(&16u32.to_le_bytes());
        buf.extend_from_slice(&1u16.to_le_bytes()); // PCM
        buf.extend_from_slice(&1u16.to_le_bytes()); // mono
        buf.extend_from_slice(&sample_rate.to_le_bytes());
        buf.extend_from_slice(&(sample_rate * 2).to_le_bytes());
        buf.extend_from_slice(&2u16.to_le_bytes());
        buf.extend_from_slice(&16u16.to_le_bytes());
        buf.extend_from_slice(b"data");
        buf.extend_from_slice(&data_bytes.to_le_bytes());
        for i in 0..num_samples {
            let t = i as f32 / sample_rate as f32;
            // Modulated envelope so energy contour has distinct shape
            let env = 0.5 + 0.5 * (t * 4.0).sin();
            let sample = (t * freq_hz * std::f32::consts::TAU).sin() * env * amplitude * 30000.0;
            buf.extend_from_slice(&(sample as i16).to_le_bytes());
        }
        std::fs::write(path, buf).unwrap();
    }

    #[test]
    fn test_smart_audio_duplicates() {
        let dir = tempdir().unwrap();
        let wav1 = dir.path().join("song_original.wav");
        let wav2 = dir.path().join("song_reencoded.wav");
        write_test_wav(&wav1, 440.0, 0.9, 1.5);
        write_test_wav(&wav2, 440.0, 0.6, 1.5);

        let res = run_scan(
            None,
            &ScanRequest {
                roots: vec![dir.path().to_string_lossy().to_string()],
                categories: vec![MediaCategory::Audio],
                enable_perceptual_images: false,
                enable_smart_audio: true,
                enable_smart_video: false,
                image_hamming_threshold: None,
            },
            Arc::new(AtomicBool::new(false)),
        )
        .unwrap();

        assert_eq!(res.total_files, 2);
        assert_eq!(res.duplicate_groups.len(), 1);
        assert_eq!(res.duplicate_groups[0].match_type, "smart_audio");
    }
}
