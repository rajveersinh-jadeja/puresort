<script lang="ts">
  import { Search, FolderOpen, Copy, Shield } from "lucide-svelte";
  import { formatBytes, quarantineAdd, revealInExplorer } from "../api";
  import type { MediaCategory, ScanResult, ScannedFile } from "../types";

  let { scanResult }: { scanResult: ScanResult | null } = $props();

  let query = $state("");
  let category = $state<"all" | MediaCategory>("all");
  let eraFilter = $state<"all" | "old_gen" | "new_gen">("all");
  let notice = $state("");

  const matches = $derived(() => {
    if (!scanResult) return [];
    const q = query.trim().toLowerCase();
    return scanResult.all_files
      .filter((f) => {
        if (category !== "all" && f.category !== category) return false;
        if (eraFilter !== "all") {
          if (f.category !== "audio") return false;
          const y = f.release_year || new Date((f.modified_unix || 0) * 1000).getFullYear();
          if (eraFilter === "old_gen" && y >= 2010) return false;
          if (eraFilter === "new_gen" && y < 2010) return false;
        }
        if (
          q &&
          !f.name.toLowerCase().includes(q) &&
          !f.path.toLowerCase().includes(q) &&
          !(f.artist ?? "").toLowerCase().includes(q) &&
          !(f.title ?? "").toLowerCase().includes(q)
        ) {
          return false;
        }
        return true;
      })
      .slice(0, 100);
  });

  async function copyPath(p: string) {
    await navigator.clipboard.writeText(p);
    notice = "Copied file path to clipboard.";
  }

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

<div class="space-y-5">
  <div class="px-1">
    <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">File Search</h1>
    <p class="mt-1 text-sm text-[#5B616B]">
      Search across all indexed documents, photos, videos, and songs.
    </p>
  </div>

  {#if notice}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E]">{notice}</div>
  {/if}

  {#if !scanResult}
    <div class="glass-panel rounded-2xl p-12 text-center">
      <Search class="h-9 w-9 mx-auto mb-3 text-[#5B616B]" />
      <p class="text-sm font-medium text-[#181A1E]">Index Empty</p>
      <p class="text-xs text-[#5B616B] mt-1">Run a Smart Scan first to search your files.</p>
    </div>
  {:else}
    <div class="glass-panel rounded-2xl p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="relative flex-1 min-w-[220px]">
        <Search class="h-4 w-4 text-[#5B616B] absolute left-3 top-1/2 -translate-y-1/2" />
        <input
          type="text"
          bind:value={query}
          placeholder="Search filename, path, artist, or title..."
          class="w-full neu-inset rounded-xl pl-9 pr-3 py-2 text-xs text-[#181A1E] placeholder:text-[#8A919C] focus:outline-none"
        />
      </div>

      <select bind:value={category} class="neu-inset rounded-xl px-3 py-2 text-xs text-[#181A1E] focus:outline-none">
        <option value="all">All types</option>
        <option value="document">Documents</option>
        <option value="image">Images</option>
        <option value="video">Videos</option>
        <option value="audio">Audio / Songs</option>
      </select>

      <select bind:value={eraFilter} class="neu-inset rounded-xl px-3 py-2 text-xs text-[#181A1E] focus:outline-none">
        <option value="all">All song eras</option>
        <option value="old_gen">Old Gen songs</option>
        <option value="new_gen">New Gen songs</option>
      </select>
    </div>

    <div class="glass-panel rounded-2xl divide-y divide-black/6 overflow-hidden">
      {#each matches() as f (f.id)}
        <div class="px-5 py-3 flex items-center justify-between gap-4 hover:bg-white/35 transition-colors">
          <div class="min-w-0">
            <div class="flex items-center gap-2">
              <span class="text-sm font-medium text-[#181A1E] truncate">{f.name}</span>
              <span class="neu-raised rounded px-1.5 py-0.5 text-[10px] uppercase text-[#5B616B]">{f.category}</span>
            </div>
            <p class="text-xs font-mono text-[#5B616B] truncate mt-0.5">{f.path}</p>
          </div>
          <div class="flex items-center gap-2 shrink-0">
            <span class="text-xs font-semibold tabular-nums text-[#181A1E] mr-2">{formatBytes(f.size)}</span>
            <button type="button" onclick={() => revealInExplorer(f.path)} class="btn-glass rounded-lg p-1.5" title="Reveal in Explorer">
              <FolderOpen class="h-3.5 w-3.5" />
            </button>
            <button type="button" onclick={() => copyPath(f.path)} class="btn-glass rounded-lg p-1.5" title="Copy Path">
              <Copy class="h-3.5 w-3.5" />
            </button>
            <button type="button" onclick={() => sendToQuarantine(f)} class="btn-glass rounded-lg p-1.5" title="Move to Quarantine">
              <Shield class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
