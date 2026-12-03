# PureSort

Windows desktop duplicate finder and smart media organizer built with **Rust (Tauri v2)**, **Svelte 5**, and **Go**.

## Download & Install (Windows 10 / 11)

1. Go to [**Releases**](https://github.com/rajveersinh-jadeja/puresort/releases/latest).
2. Download the Windows installer (`.exe` or `.msi`) and run it.
3. Launch **PureSort** from your Start Menu — no Go, Rust, or Node.js installation required.

## Features

- **10-Module Monochrome Frosted-Glass Workspace**: `Overview`, `Smart Scan`, `Duplicates`, `Organizer`, `Storage Analyzer`, `File Search`, `History`, `Quarantine`, `Automation`, and `Settings`.
- **All-Media Duplicate Detection**: Exact BLAKE3 hashing plus perceptual image matching (dHash), smart audio matching (Lofty + Symphonia), and video sample matching.
- **Safe Removal**: Move duplicates to **Quarantine** (with 1-click Restore), **Windows Recycle Bin**, or **Permanent Delete**.
- **Smart Organization**: Sort **Old Gen** vs **New Gen** songs by release year, quality (`Lossless` vs `Lossy`), and version (`Original`, `Remaster`, `Remix`, `Live`, `Acoustic`), plus optional clean song renaming and empty folder cleanup.
- **AI & DPAPI Key Vault**: Supports **Google Gemini**, **xAI Grok**, and **NVIDIA NIM** (encrypted per Windows user via DPAPI) or full **Offline Mode**.
