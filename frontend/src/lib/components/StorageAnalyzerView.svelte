<script lang="ts">
  import { HardDrive, FolderOpen, Shield } from "lucide-svelte";
  import { formatBytes, quarantineAdd, revealInExplorer } from "../api";
  import type { ScanResult, ScannedFile } from "../types";

  let {
    scanResult,
    cutoffYear = 2010,
  }: {
    scanResult: ScanResult | null;
    cutoffYear?: number;
  } = $props();

  let notice = $state("");

  const largestFiles = $derived(
    scanResult
      ? [...scanResult.all_files].sort((a, b) => b.size - a.size).slice(0, 20)
      : []
  );

  const topFolders = $derived(() => {
    if (!scanResult) return [];
    const map = new Map<string, { size: number; count: number }>();
    for (const f of scanResult.all_files) {
      const idx = Math.max(f.path.lastIndexOf("\\"), f.path.lastIndexOf("/"));
      const dir = idx > 0 ? f.path.slice(0, idx) : f.path;
      const cur = map.get(dir) ?? { size: 0, count: 0 };
      cur.size += f.size;
      cur.count += 1;
      map.set(dir, cur);
    }
    return [...map.entries()]
      .sort((a, b) => b[1].size - a[1].size)
      .slice(0, 10);
  });

  const songEraSplit = $derived(() => {
    let oldCount = 0;
    let oldBytes = 0;
    let newCount = 0;
    let newBytes = 0;
    if (!scanResult) return { oldCount, oldBytes, newCount, newBytes };
    for (const f of scanResult.all_files) {
      if (f.category !== "audio") continue;
      const y = f.release_year || new Date((f.modified_unix || 0) * 1000).getFullYear();
      if (y > 0 && y < cutoffYear) {
        oldCount++;
        oldBytes += f.size;
      } else {
        newCount++;
        newBytes += f.size;
      }
    }
    return { oldCount, oldBytes, newCount, newBytes };
  });

  async function sendToQuarantine(f: ScannedFile) {
    try {
      const res = await quarantineAdd([
        {
          original_path: f.path,
          file_name: f.name,
          category: f.category,
          size: f.size,
          blake3: f.blake3,
        },
      ]);
      if (res.processed_count > 0) {
        notice = `Moved "${f.name}" to Quarantine.`;
      }
    } catch (e) {
      notice = String(e);
    }
  }
</script>

<div class="space-y-6">
  <div class="px-1">
    <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Storage Analyzer</h1>
    <p class="mt-1 text-sm text-[#5B616B]">
      Inspect heaviest folders, largest files, and Old Gen vs New Gen music footprint.
    </p>
  </div>

  {#if notice}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E]">{notice}</div>
  {/if}

  {#if !scanResult}
    <div class="glass-panel rounded-2xl p-12 text-center">
      <HardDrive class="h-9 w-9 mx-auto mb-3 text-[#5B616B]" />
      <p class="text-sm font-medium text-[#181A1E]">No Scan Data Yet</p>
      <p class="text-xs text-[#5B616B] mt-1">Run a Smart Scan first to analyze folder and file sizes.</p>
    </div>
  {:else}
    {@const eras = songEraSplit()}
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <div class="glass-card rounded-2xl p-5">
        <div class="text-xs text-[#5B616B]">Old Gen Songs (Pre-{cutoffYear})</div>
        <div class="text-xl font-semibold tabular-nums text-[#181A1E] mt-1">
          {eras.oldCount} tracks • {formatBytes(eras.oldBytes)}
        </div>
      </div>
      <div class="glass-card rounded-2xl p-5">
        <div class="text-xs text-[#5B616B]">New Gen Songs ({cutoffYear}+)</div>
        <div class="text-xl font-semibold tabular-nums text-[#181A1E] mt-1">
          {eras.newCount} tracks • {formatBytes(eras.newBytes)}
        </div>
      </div>
    </div>

    <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <div class="glass-panel rounded-2xl p-5 space-y-3">
        <h2 class="text-sm font-semibold text-[#181A1E]">Top Folders by Size</h2>
        <div class="space-y-2 max-h-96 overflow-y-auto pr-1">
          {#each topFolders() as [dir, info]}
            <div class="neu-inset rounded-xl px-3.5 py-2.5 flex items-center justify-between gap-3 text-xs">
              <div class="min-w-0">
                <div class="font-mono text-[#181A1E] truncate" title={dir}>{dir}</div>
                <div class="text-[11px] text-[#5B616B] tabular-nums">{info.count} files</div>
              </div>
              <span class="font-semibold tabular-nums text-[#181A1E] shrink-0">{formatBytes(info.size)}</span>
            </div>
          {/each}
        </div>
      </div>

      <div class="glass-panel rounded-2xl p-5 space-y-3">
        <h2 class="text-sm font-semibold text-[#181A1E]">Largest Files</h2>
        <div class="space-y-2 max-h-96 overflow-y-auto pr-1">
          {#each largestFiles as f}
            <div class="neu-inset rounded-xl px-3.5 py-2.5 flex items-center justify-between gap-3 text-xs">
              <div class="min-w-0">
                <div class="font-medium text-[#181A1E] truncate">{f.name}</div>
                <div class="font-mono text-[11px] text-[#5B616B] truncate">{f.path}</div>
              </div>
              <div class="flex items-center gap-2 shrink-0">
                <span class="font-semibold tabular-nums text-[#181A1E]">{formatBytes(f.size)}</span>
                <button
                  type="button"
                  onclick={() => revealInExplorer(f.path)}
                  class="btn-glass rounded-lg p-1.5"
                  title="Reveal in Explorer"
                >
                  <FolderOpen class="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  onclick={() => sendToQuarantine(f)}
                  class="btn-glass rounded-lg p-1.5"
                  title="Move to Quarantine"
                >
                  <Shield class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</div>
