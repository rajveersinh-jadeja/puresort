use std::fs;
use std::path::Path;

use crate::models::{DeleteFailure, DeleteRequest, DeleteResult};

/// Deletes duplicate files either safely via the Windows Recycle Bin (default)
/// or permanently if `req.permanent` is true.
pub fn delete_files(req: &DeleteRequest) -> DeleteResult {
    let mut deleted_paths = Vec::new();
    let mut failed = Vec::new();
    let mut reclaimed_bytes: u64 = 0;

    for raw_path in &req.paths {
        let p = Path::new(raw_path);
        let size = fs::metadata(p).map(|m| m.len()).unwrap_or(0);

        let res = if req.permanent {
            fs::remove_file(p).map_err(|e| e.to_string())
        } else {
            trash::delete(p).map_err(|e| e.to_string())
        };

        match res {
            Ok(_) => {
                reclaimed_bytes += size;
                deleted_paths.push(raw_path.clone());
            }
            Err(err) => {
                failed.push(DeleteFailure {
                    path: raw_path.clone(),
                    error: err,
                });
            }
        }
    }

    DeleteResult {
        deleted_paths,
        failed,
        reclaimed_bytes,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use tempfile::tempdir;

    #[test]
    fn test_permanent_delete_and_reclaimed_bytes() {
        let dir = tempdir().unwrap();
        let file_path = dir.path().join("dup.txt");
        fs::write(&file_path, b"hello duplicate").unwrap();

        let res = delete_files(&DeleteRequest {
            paths: vec![file_path.to_string_lossy().to_string()],
            permanent: true,
        });
        assert_eq!(res.deleted_paths.len(), 1);
        assert_eq!(res.failed.len(), 0);
        assert_eq!(res.reclaimed_bytes, 15);
        assert!(!file_path.exists());
    }
}
