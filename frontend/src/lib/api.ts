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

export async function getOverview(): Promise<import("./types").OverviewStats> {
  return invoke("get_overview");
}

export async function quarantineList(): Promise<{ items: import("./types").QuarantineItem[] }> {
  return invoke("quarantine_list");
}

export async function quarantineAdd(
  items: {
    original_path: string;
    file_name: string;
    category: import("./types").MediaCategory;
    size: number;
    blake3: string;
  }[]
): Promise<import("./types").QuarantineActionResponse> {
  return invoke("quarantine_add", { payload: { items } });
}

export async function quarantineRestore(ids: string[]): Promise<import("./types").QuarantineActionResponse> {
  return invoke("quarantine_restore", { payload: { ids } });
}

export async function quarantinePurge(ids: string[]): Promise<import("./types").QuarantineActionResponse> {
  return invoke("quarantine_purge", { payload: { ids } });
}

export async function automationList(): Promise<{ rules: import("./types").AutomationRule[] }> {
  return invoke("automation_list");
}

export async function automationSave(
  rule: Partial<import("./types").AutomationRule>
): Promise<import("./types").AutomationRule> {
  return invoke("automation_save", { payload: rule });
}

export async function automationDelete(id: string): Promise<{ ok: boolean }> {
  return invoke("automation_delete", { id });
}

export async function automationRunNow(id: string): Promise<import("./types").AutomationRule> {
  return invoke("automation_run_now", { id });
}

export async function revealInExplorer(path: string): Promise<void> {
  return invoke("reveal_in_explorer", { path });
}

export async function readAudioPreview(path: string): Promise<string> {
  return invoke("read_audio_preview", { path });
}

export async function executeOrganizationWithCleanup(
  destinationDir: string,
  moves: import("./types").PlannedMove[],
  cleanupEmptyFolders: boolean
): Promise<import("./types").ExecuteMoveResponse> {
  return invoke("execute_organization", {
    payload: {
      destination_dir: destinationDir,
      moves,
      cleanup_empty_folders: cleanupEmptyFolders,
    },
  });
}
