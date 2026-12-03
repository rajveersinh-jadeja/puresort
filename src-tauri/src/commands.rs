use std::io::Cursor;
use std::path::Path;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;

use base64::{engine::general_purpose::STANDARD as B64, Engine as _};
use image::imageops::FilterType;
use image::ImageReader;
use serde_json::Value;
use tauri::{AppHandle, State};

use crate::deleter;
use crate::models::{DeleteRequest, DeleteResult, DuplicateGroup, ScanRequest, ScanResult};
use crate::scanner;
use crate::sidecar::SidecarState;

pub struct ScanCancelState {
    pub flag: Arc<AtomicBool>,
}

impl Default for ScanCancelState {
    fn default() -> Self {
        Self {
            flag: Arc::new(AtomicBool::new(false)),
        }
    }
}

#[tauri::command]
pub async fn get_settings(sidecar: State<'_, SidecarState>) -> Result<Value, String> {
    sidecar.get_json("/settings").await
}

#[tauri::command]
pub async fn save_settings(
    sidecar: State<'_, SidecarState>,
    payload: Value,
) -> Result<Value, String> {
    sidecar.put_json("/settings", &payload).await
}

#[tauri::command]
pub async fn test_ai_connection(
    sidecar: State<'_, SidecarState>,
    payload: Value,
) -> Result<Value, String> {
    sidecar.post_json("/settings/test-ai", &payload).await
}

#[tauri::command]
pub async fn start_scan(
    app: AppHandle,
    sidecar: State<'_, SidecarState>,
    cancel_state: State<'_, ScanCancelState>,
    req: ScanRequest,
) -> Result<ScanResult, String> {
    cancel_state.flag.store(false, Ordering::Relaxed);
    let flag = Arc::clone(&cancel_state.flag);
    let app_clone = app.clone();

    let mut result = tokio::task::spawn_blocking(move || scanner::run_scan(Some(&app_clone), &req, flag))
        .await
        .map_err(|e| format!("scan worker panic: {}", e))??;

    // Ask the Go engine to rank duplicate groups according to user preferences.
    if !result.duplicate_groups.is_empty() {
        let rank_req = serde_json::json!({
            "groups": result.duplicate_groups
        });
        let ranked_resp: Value = sidecar.post_json("/duplicates/rank", &rank_req).await?;
        if let Some(groups_val) = ranked_resp.get("groups") {
            if let Ok(ranked_groups) =
                serde_json::from_value::<Vec<DuplicateGroup>>(groups_val.clone())
            {
                result.total_reclaimable_bytes =
                    ranked_groups.iter().map(|g| g.reclaim_bytes).sum();
                result.duplicate_groups = ranked_groups;
            }
        }
    }

    Ok(result)
}

#[tauri::command]
pub fn cancel_scan(cancel_state: State<'_, ScanCancelState>) {
    cancel_state.flag.store(true, Ordering::Relaxed);
}

#[tauri::command]
pub async fn delete_duplicates(req: DeleteRequest) -> Result<DeleteResult, String> {
    tokio::task::spawn_blocking(move || deleter::delete_files(&req))
        .await
        .map_err(|e| format!("delete worker failed: {}", e))
}

#[tauri::command]
pub async fn preview_organization(
    sidecar: State<'_, SidecarState>,
    payload: Value,
) -> Result<Value, String> {
    sidecar.post_json("/organize/plan", &payload).await
}

#[tauri::command]
pub async fn execute_organization(
    sidecar: State<'_, SidecarState>,
    payload: Value,
) -> Result<Value, String> {
    sidecar.post_json("/organize/execute", &payload).await
}

#[tauri::command]
pub async fn get_history(sidecar: State<'_, SidecarState>) -> Result<Value, String> {
    sidecar.get_json("/history").await
}

#[tauri::command]
pub async fn undo_batch(
    sidecar: State<'_, SidecarState>,
    batch_id: String,
) -> Result<Value, String> {
    let path = format!("/history/undo/{}", batch_id);
    sidecar.post_json(&path, &serde_json::json!({})).await
}

#[tauri::command]
pub async fn read_image_thumbnail(path: String) -> Result<String, String> {
    tokio::task::spawn_blocking(move || {
        let reader = ImageReader::open(Path::new(&path))
            .map_err(|e| e.to_string())?
            .with_guessed_format()
            .map_err(|e| e.to_string())?;
        let img = reader.decode().map_err(|e| e.to_string())?;
        let thumb = img.resize(256, 256, FilterType::Triangle);
        let mut buf = Cursor::new(Vec::new());
        thumb
            .write_to(&mut buf, image::ImageFormat::Jpeg)
            .map_err(|e| e.to_string())?;
        Ok(format!("data:image/jpeg;base64,{}", B64.encode(buf.into_inner())))
    })
    .await
    .map_err(|e| e.to_string())?
}
