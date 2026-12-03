use std::io::{BufRead, BufReader};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::Mutex;

use reqwest::Client;
use serde::de::DeserializeOwned;
use serde::Serialize;
use tauri::{AppHandle, Manager};
use uuid::Uuid;

pub struct SidecarState {
    pub base_url: String,
    pub token: String,
    pub client: Client,
    child: Mutex<Option<Child>>,
}

impl Drop for SidecarState {
    fn drop(&mut self) {
        if let Ok(mut guard) = self.child.lock() {
            if let Some(mut ch) = guard.take() {
                let _ = ch.kill();
                let _ = ch.wait();
            }
        }
    }
}

impl SidecarState {
    pub fn spawn(app: &AppHandle) -> Result<Self, String> {
        let exe_path = resolve_engine_binary(app)?;
        let token = Uuid::new_v4().to_string();

        let mut cmd = Command::new(&exe_path);
        cmd.arg("--port")
            .arg("0")
            .arg("--token")
            .arg(&token)
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());

        #[cfg(target_os = "windows")]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x08000000;
            cmd.creation_flags(CREATE_NO_WINDOW);
        }

        let mut child = cmd
            .spawn()
            .map_err(|e| format!("failed to launch Go engine ({}): {}", exe_path.display(), e))?;

        let stdout = child
            .stdout
            .take()
            .ok_or_else(|| "Go engine stdout missing".to_string())?;
        let mut reader = BufReader::new(stdout);
        let mut line = String::new();
        reader
            .read_line(&mut line)
            .map_err(|e| format!("failed reading Go engine startup line: {}", e))?;

        let port = parse_ready_port(&line).ok_or_else(|| {
            format!("unexpected Go engine startup output: {:?}", line.trim())
        })?;

        Ok(Self {
            base_url: format!("http://127.0.0.1:{}", port),
            token,
            client: Client::new(),
            child: Mutex::new(Some(child)),
        })
    }

    pub async fn get_json<T: DeserializeOwned>(&self, path: &str) -> Result<T, String> {
        let url = format!("{}{}", self.base_url, path);
        let resp = self
            .client
            .get(&url)
            .bearer_auth(&self.token)
            .send()
            .await
            .map_err(|e| e.to_string())?;
        decode_response(resp).await
    }

    pub async fn post_json<B: Serialize, T: DeserializeOwned>(
        &self,
        path: &str,
        body: &B,
    ) -> Result<T, String> {
        let url = format!("{}{}", self.base_url, path);
        let resp = self
            .client
            .post(&url)
            .bearer_auth(&self.token)
            .json(body)
            .send()
            .await
            .map_err(|e| e.to_string())?;
        decode_response(resp).await
    }

    pub async fn put_json<B: Serialize, T: DeserializeOwned>(
        &self,
        path: &str,
        body: &B,
    ) -> Result<T, String> {
        let url = format!("{}{}", self.base_url, path);
        let resp = self
            .client
            .put(&url)
            .bearer_auth(&self.token)
            .json(body)
            .send()
            .await
            .map_err(|e| e.to_string())?;
        decode_response(resp).await
    }
}

async fn decode_response<T: DeserializeOwned>(resp: reqwest::Response) -> Result<T, String> {
    let status = resp.status();
    let text = resp.text().await.map_err(|e| e.to_string())?;
    if !status.is_success() {
        if let Ok(v) = serde_json::from_str::<serde_json::Value>(&text) {
            if let Some(msg) = v.get("error").and_then(|e| e.as_str()) {
                return Err(msg.to_string());
            }
        }
        return Err(format!("Go engine HTTP {}: {}", status, text));
    }
    serde_json::from_str::<T>(&text).map_err(|e| format!("decode JSON: {} ({})", e, text))
}

fn parse_ready_port(line: &str) -> Option<u16> {
    let trimmed = line.trim();
    let json_part = trimmed.strip_prefix("READY ")?;
    let val: serde_json::Value = serde_json::from_str(json_part).ok()?;
    val.get("port")?.as_u64().and_then(|p| u16::try_from(p).ok())
}

fn resolve_engine_binary(app: &AppHandle) -> Result<PathBuf, String> {
    let candidates = [
        // Bundled sidecar next to app executable
        std::env::current_exe()
            .ok()
            .and_then(|p| p.parent().map(|d| d.join("vaultclean-engine.exe"))),
        std::env::current_exe()
            .ok()
            .and_then(|p| p.parent().map(|d| d.join("vaultclean-engine-x86_64-pc-windows-msvc.exe"))),
        std::env::current_exe()
            .ok()
            .and_then(|p| p.parent().map(|d| d.join("vaultclean-engine-x86_64-pc-windows-gnu.exe"))),
        // Tauri resource dir
        app.path()
            .resource_dir()
            .ok()
            .map(|d| d.join("binaries").join("vaultclean-engine-x86_64-pc-windows-msvc.exe")),
        app.path()
            .resource_dir()
            .ok()
            .map(|d| d.join("binaries").join("vaultclean-engine-x86_64-pc-windows-gnu.exe")),
        // Dev fallback in workspace
        Some(PathBuf::from("binaries/vaultclean-engine-x86_64-pc-windows-msvc.exe")),
        Some(PathBuf::from("binaries/vaultclean-engine-x86_64-pc-windows-gnu.exe")),
        Some(PathBuf::from("src-tauri/binaries/vaultclean-engine-x86_64-pc-windows-msvc.exe")),
        Some(PathBuf::from("src-tauri/binaries/vaultclean-engine-x86_64-pc-windows-gnu.exe")),
        Some(PathBuf::from("../engine-go/bin/vaultclean-engine.exe")),
    ];

    for c in candidates.into_iter().flatten() {
        if c.exists() {
            return Ok(c);
        }
    }
    Err("Could not locate vaultclean-engine.exe sidecar binary".to_string())
}
