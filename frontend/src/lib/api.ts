import { invoke } from "@tauri-apps/api/core";
import { listen, type UnlistenFn } from "@tauri-apps/api/event";
import { open } from "@tauri-apps/plugin-dialog";
import type {
  AIProvider,
  AppSettings,
  DeleteResult,
  ExecuteMoveResponse,
  MoveBatchSummary,
  OrganizePlanResponse,
  OrganizeRules,
  PlannedMove,
  SaveSettingsRequest,
  ScanProgressEvent,
  ScanRequest,
  ScanResult,
  ScannedFile,
  UndoBatchResponse,
} from "./types";

export async function getSettings(): Promise<AppSettings> {
  return invoke<AppSettings>("get_settings");
}

export async function saveSettings(payload: SaveSettingsRequest): Promise<AppSettings> {
  return invoke<AppSettings>("save_settings", { payload });
}

export async function testAIConnection(
  provider: AIProvider,
  apiKey: string,
  model?: string,
  baseUrl?: string
): Promise<{ ok: boolean; reply: string }> {
  return invoke("test_ai_connection", {
    payload: {
      provider,
      api_key: apiKey,
      model: model ?? "",
      base_url: baseUrl ?? "",
    },
  });
}

export async function pickFolders(multiple = true): Promise<string[]> {
  const selected = await open({
    directory: true,
    multiple,
    title: multiple ? "Select folders to scan for duplicates" : "Select destination folder",
  });
  if (!selected) return [];
  return Array.isArray(selected) ? selected : [selected];
}

export async function startScan(req: ScanRequest): Promise<ScanResult> {
  return invoke<ScanResult>("start_scan", { req });
}

export async function cancelScan(): Promise<void> {
  return invoke("cancel_scan");
}

export async function onScanProgress(
  handler: (evt: ScanProgressEvent) => void
): Promise<UnlistenFn> {
  return listen<ScanProgressEvent>("scan://progress", (e) => handler(e.payload));
}

export async function deleteDuplicates(paths: string[], permanent: boolean): Promise<DeleteResult> {
  return invoke<DeleteResult>("delete_duplicates", {
    req: { paths, permanent },
  });
}

export async function previewOrganization(
  destinationDir: string,
  files: ScannedFile[],
  rules: OrganizeRules
): Promise<OrganizePlanResponse> {
  return invoke<OrganizePlanResponse>("preview_organization", {
    payload: {
      destination_dir: destinationDir,
      files,
      rules,
    },
  });
}

export async function executeOrganization(
  destinationDir: string,
  moves: PlannedMove[]
): Promise<ExecuteMoveResponse> {
  return invoke<ExecuteMoveResponse>("execute_organization", {
    payload: {
      destination_dir: destinationDir,
      moves,
    },
  });
}

export async function getHistory(): Promise<{ batches: MoveBatchSummary[] }> {
  return invoke("get_history");
}

export async function undoBatch(batchId: string): Promise<UndoBatchResponse> {
  return invoke<UndoBatchResponse>("undo_batch", { batchId });
}

export async function readImageThumbnail(path: string): Promise<string> {
  return invoke<string>("read_image_thumbnail", { path });
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val >= 10 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function formatDuration(ms?: number): string {
  if (!ms || ms <= 0) return "";
  const totalSec = Math.floor(ms / 1000);
  const m = Math.floor(totalSec / 60);
  const s = totalSec % 60;
  return `${m}:${s.toString().padStart(2, "0")}`;
}
