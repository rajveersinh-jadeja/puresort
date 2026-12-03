pub mod commands;
pub mod deleter;
pub mod models;
pub mod scanner;
pub mod sidecar;

use commands::ScanCancelState;
use sidecar::SidecarState;
use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_shell::init())
        .manage(ScanCancelState::default())
        .setup(|app| {
            let sidecar = SidecarState::spawn(app.handle())
                .map_err(|e| Box::new(std::io::Error::new(std::io::ErrorKind::Other, e)))?;
            app.manage(sidecar);
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::get_settings,
            commands::save_settings,
            commands::test_ai_connection,
            commands::start_scan,
            commands::cancel_scan,
            commands::delete_duplicates,
            commands::preview_organization,
            commands::execute_organization,
            commands::get_history,
            commands::undo_batch,
            commands::read_image_thumbnail,
            commands::get_overview,
            commands::quarantine_list,
            commands::quarantine_add,
            commands::quarantine_restore,
            commands::quarantine_purge,
            commands::automation_list,
            commands::automation_save,
            commands::automation_delete,
            commands::automation_run_now,
            commands::reveal_in_explorer,
            commands::read_audio_preview,
        ])
        .run(tauri::generate_context!())
        .expect("error while running VaultClean");
}
