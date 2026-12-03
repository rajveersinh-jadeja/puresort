<script lang="ts">
  import { Trash2, ArrowRight, Check, Sparkles, ShieldAlert, Image as ImageIcon, Search, Shield, Play, Pause } from "lucide-svelte";
  import { deleteDuplicates, formatBytes, formatDuration, quarantineAdd, readAudioPreview, readImageThumbnail } from "../api";
  import type { DuplicateGroup, MediaCategory, ScanResult, ScannedFile } from "../types";

  let {
    scanResult,
    onRemovedAndProceed,
  }: {
    scanResult: ScanResult;
    onRemovedAndProceed: (deletedPaths: Set<string>, reclaimedBytes: number) => void;
  } = $props();

  let categoryFilter = $state<"all" | MediaCategory>("all");
  let matchFilter = $state<"all" | "exact" | "smart">("all");
  let searchQuery = $state("");
  let permanentDelete = $state(false);
  let deleting = $state(false);
  let confirmOpen = $state(false);
  let deleteNotice = $state("");
  let deleteError = $state("");
  let thumbnails = $state<Record<string, string>>({});
  let playingAudioId = $state<string | null>(null);
  let audioEl = $state<HTMLAudioElement | null>(null);

  async function toggleAudioPreview(file: ScannedFile) {
    if (playingAudioId === file.id && audioEl) {
      audioEl.pause();
      playingAudioId = null;
      return;
    }
    try {
      const src = await readAudioPreview(file.path);
      if (audioEl) {
        audioEl.pause();
      }
      const next = new Audio(src);
      next.onended = () => (playingAudioId = null);
      audioEl = next;
      playingAudioId = file.id;
      await next.play();
    } catch (e) {
      deleteError = String(e);
    }
  }

  async function moveSelectedToQuarantine() {
    const filesToQ = scanResult.duplicate_groups
      .flatMap((g) => g.files)
      .filter((f) => markedForDelete[f.id] && !removedPaths.has(f.path));
    if (filesToQ.length === 0) return;
    deleting = true;
    deleteError = "";
    try {
      const res = await quarantineAdd(
        filesToQ.map((f) => ({
          original_path: f.path,
          file_name: f.name,
          category: f.category,
          size: f.size,
          blake3: f.blake3,
        }))
      );
      const nextRemoved = new Set(removedPaths);
      for (const f of filesToQ) nextRemoved.add(f.path);
      removedPaths = nextRemoved;
      deleteNotice = `Moved ${res.processed_count} duplicate(s) (${formatBytes(res.total_bytes)}) to Quarantine Vault.`;
    } catch (e) {
      deleteError = String(e);
    } finally {
      deleting = false;
    }
  }

  let markedForDelete = $state<Record<string, boolean>>({});
  let removedPaths = $state<Set<string>>(new Set());

  function applyKeepStrategy(strategy: "recommended" | "newest" | "oldest" | "largest") {
    const next: Record<string, boolean> = {};
    for (const g of scanResult.duplicate_groups) {
      const active = g.files.filter((f) => !removedPaths.has(f.path));
      if (active.length < 2) continue;

      let keepId = g.keep_file_id;
      if (strategy === "newest") {
        keepId = [...active].sort((a, b) => b.modified_unix - a.modified_unix)[0].id;
      } else if (strategy === "oldest") {
        keepId = [...active].sort((a, b) => a.modified_unix - b.modified_unix)[0].id;
      } else if (strategy === "largest") {
        keepId = [...active].sort((a, b) => b.size - a.size)[0].id;
      } else if (!active.some((f) => f.id === keepId)) {
        keepId = active[0].id;
      }

      for (const f of active) {
        next[f.id] = f.id !== keepId;
      }
    }
    markedForDelete = next;
  }

  $effect(() => {
    applyKeepStrategy("recommended");
  });

  async function loadThumb(fileId: string, path: string) {
    if (thumbnails[fileId]) return;
    try {
      const url = await readImageThumbnail(path);
      thumbnails = { ...thumbnails, [fileId]: url };
    } catch {
      // Ignore unreadable thumbnails
    }
  }

  const visibleGroups = $derived(
    scanResult.duplicate_groups.filter((g) => {
      const remaining = g.files.filter((f) => !removedPaths.has(f.path));
      if (remaining.length < 2) return false;
      if (categoryFilter !== "all" && g.category !== categoryFilter) return false;
      if (matchFilter === "exact" && g.match_type !== "exact") return false;
      if (matchFilter === "smart" && g.match_type === "exact") return false;
      const q = searchQuery.trim().toLowerCase();
      if (q && !remaining.some((f) => f.name.toLowerCase().includes(q) || f.path.toLowerCase().includes(q))) {
        return false;
      }
      return true;
    })
  );

  const selectedPaths = $derived(
    scanResult.duplicate_groups
      .flatMap((g) => g.files)
      .filter((f) => markedForDelete[f.id] && !removedPaths.has(f.path))
      .map((f) => f.path)
  );

  const selectedBytes = $derived(
    scanResult.duplicate_groups
      .flatMap((g) => g.files)
      .filter((f) => markedForDelete[f.id] && !removedPaths.has(f.path))
      .reduce((acc, f) => acc + f.size, 0)
  );

  function toggleFile(file: ScannedFile) {
    markedForDelete = {
      ...markedForDelete,
      [file.id]: !markedForDelete[file.id],
    };
  }

  function formatMatchLabel(g: DuplicateGroup): string {
    switch (g.match_type) {
      case "exact":
        return "Exact match";
      case "perceptual_image":
        return `Similar photo (${g.similarity}%)`;
      case "smart_audio":
        return "Matching song";
      case "smart_video":
        return "Matching video";
      default:
        return g.match_type;
    }
  }

  async function confirmRemoval() {
    if (selectedPaths.length === 0) return;
    deleting = true;
    deleteError = "";
    try {
      const res = await deleteDuplicates(selectedPaths, permanentDelete);
      const nextRemoved = new Set(removedPaths);
      for (const p of res.deleted_paths) {
        nextRemoved.add(p);
      }
      removedPaths = nextRemoved;
      confirmOpen = false;
      deleteNotice = `Removed ${res.deleted_paths.length} duplicate file(s) (${formatBytes(res.reclaimed_bytes)} freed)${
        permanentDelete ? " permanently." : " to the Windows Recycle Bin."
      }`;
      if (res.failed.length > 0) {
        deleteError = `${res.failed.length} file(s) could not be removed: ${res.failed[0].error}`;
      }
    } catch (e) {
      deleteError = String(e);
    } finally {
      deleting = false;
    }
  }
</script>

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-4 px-1">
    <div>
      <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Review Duplicates</h1>
      <p class="text-sm text-[#5B616B] mt-0.5">
        Checked {scanResult.total_files} files in {(scanResult.duration_ms / 1000).toFixed(1)}s. Confirm which copies to keep before organizing.
      </p>
    </div>

    <button
      type="button"
      onclick={() => onRemovedAndProceed(removedPaths, selectedBytes)}
      class="btn-primary inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-semibold"
    >
      Next: Choose Destination
      <ArrowRight class="h-3.5 w-3.5" />
    </button>
  </div>

  <div class="grid grid-cols-3 gap-4">
    <div class="glass-card rounded-2xl px-5 py-4">
      <div class="text-xs text-[#5B616B]">Duplicate groups</div>
      <div class="text-xl font-semibold tabular-nums text-[#181A1E] mt-1">{visibleGroups.length}</div>
    </div>
    <div class="glass-card rounded-2xl px-5 py-4">
      <div class="text-xs text-[#5B616B]">Marked for removal</div>
      <div class="text-xl font-semibold tabular-nums text-[#181A1E] mt-1">{selectedPaths.length} files</div>
    </div>
    <div class="glass-card rounded-2xl px-5 py-4">
      <div class="text-xs text-[#5B616B]">Space to reclaim</div>
      <div class="text-xl font-semibold tabular-nums text-[#181A1E] mt-1">{formatBytes(selectedBytes)}</div>
    </div>
  </div>

  {#if deleteNotice}
    <div class="flex flex-wrap items-center justify-between gap-3 glass-panel rounded-2xl px-5 py-3.5 text-xs text-[#181A1E]">
      <span>{deleteNotice}</span>
      <button
        type="button"
        onclick={() => onRemovedAndProceed(removedPaths, 0)}
        class="btn-primary inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 font-semibold"
      >
        Choose Destination Folder
        <ArrowRight class="h-3.5 w-3.5" />
      </button>
    </div>
  {/if}

  {#if deleteError}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E] border border-[#181A1E]/25">
      {deleteError}
    </div>
  {/if}

  <div class="glass-panel rounded-2xl p-4 space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-1 neu-inset rounded-xl p-1">
        {#each (["all", "document", "image", "video", "audio"] as const) as tab}
          <button
            type="button"
            onclick={() => (categoryFilter = tab)}
            class="rounded-lg px-3 py-1.5 text-xs font-medium capitalize transition-colors {categoryFilter === tab
              ? 'bg-[#1C1E22] text-white'
              : 'text-[#5B616B] hover:text-[#181A1E]'}"
          >
            {tab}
          </button>
        {/each}
      </div>

      <div class="flex items-center gap-2.5">
        <div class="relative">
          <Search class="h-3.5 w-3.5 text-[#5B616B] absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            bind:value={searchQuery}
            placeholder="Filter by name or path..."
            class="neu-inset rounded-xl pl-8 pr-3 py-1.5 text-xs text-[#181A1E] placeholder:text-[#8A919C] focus:outline-none w-52"
          />
        </div>

        <select
          bind:value={matchFilter}
          class="neu-inset rounded-xl px-3 py-1.5 text-xs text-[#181A1E] focus:outline-none"
        >
          <option value="all">All match types</option>
          <option value="exact">Exact copies only</option>
          <option value="smart">Smart / similar only</option>
        </select>
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3 border-t border-black/8 pt-3">
      <div class="flex flex-wrap items-center gap-2 text-xs">
        <span class="text-[#5B616B]">Auto-select:</span>
        <button
          type="button"
          onclick={() => applyKeepStrategy("recommended")}
          class="btn-glass inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5"
        >
          <Sparkles class="h-3 w-3" />
          Best Quality
        </button>
        <button
          type="button"
          onclick={() => applyKeepStrategy("newest")}
          class="btn-glass rounded-lg px-2.5 py-1.5"
        >
          Keep Newest
        </button>
        <button
          type="button"
          onclick={() => applyKeepStrategy("oldest")}
          class="btn-glass rounded-lg px-2.5 py-1.5"
        >
          Keep Oldest
        </button>
        <button
          type="button"
          onclick={() => applyKeepStrategy("largest")}
          class="btn-glass rounded-lg px-2.5 py-1.5"
        >
          Keep Largest
        </button>
      </div>

      <div class="flex items-center gap-3">
        <label class="flex items-center gap-1.5 text-xs text-[#5B616B] cursor-pointer">
          <input type="checkbox" bind:checked={permanentDelete} />
          Permanent delete
        </label>

        <button
          type="button"
          onclick={moveSelectedToQuarantine}
          disabled={selectedPaths.length === 0 || deleting}
          class="btn-primary inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold disabled:opacity-35"
        >
          <Shield class="h-3.5 w-3.5" />
          Quarantine {selectedPaths.length} ({formatBytes(selectedBytes)})
        </button>

        <button
          type="button"
          onclick={() => (confirmOpen = true)}
          disabled={selectedPaths.length === 0 || deleting}
          class="btn-glass inline-flex items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-medium disabled:opacity-35"
        >
          <Trash2 class="h-3.5 w-3.5" />
          {permanentDelete ? "Delete" : "Recycle Bin"}
        </button>
      </div>
    </div>
  </div>

  {#if visibleGroups.length === 0}
    <div class="glass-panel rounded-2xl p-12 text-center space-y-3">
      <div class="mx-auto h-11 w-11 rounded-2xl neu-raised flex items-center justify-center text-[#181A1E]">
        <Check class="h-5 w-5" />
      </div>
      <h3 class="text-base font-semibold text-[#181A1E]">No Duplicates Pending</h3>
      <p class="text-xs text-[#5B616B] max-w-md mx-auto">
        All detected duplicates have been handled or none matched your filter. Continue to pick a destination folder and organize your files.
      </p>
      <button
        type="button"
        onclick={() => onRemovedAndProceed(removedPaths, 0)}
        class="btn-primary inline-flex items-center gap-2 rounded-xl px-5 py-2.5 text-xs font-semibold"
      >
        Choose Destination &amp; Organize
        <ArrowRight class="h-3.5 w-3.5" />
      </button>
    </div>
  {:else}
    <div class="space-y-4">
      {#each visibleGroups as group (group.group_id)}
        <div class="glass-panel rounded-2xl overflow-hidden">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-black/8 bg-white/35 px-5 py-3 text-xs">
            <div class="flex items-center gap-2.5">
              <span class="neu-raised rounded-md px-2 py-0.5 font-medium text-[#181A1E] capitalize">
                {group.category}
              </span>
              <span class="text-[#5B616B]">{formatMatchLabel(group)}</span>
            </div>
            <div class="text-[#5B616B]">
              Suggested keep: <span class="text-[#181A1E] font-medium">{group.keep_reason}</span>
            </div>
          </div>

          <div class="divide-y divide-black/6">
            {#each group.files.filter((f) => !removedPaths.has(f.path)) as file (file.id)}
              {@const isRemove = !!markedForDelete[file.id]}
              <div class="flex items-center justify-between gap-4 px-5 py-3.5 transition-colors hover:bg-white/35">
                <div class="flex items-center gap-3.5 min-w-0">
                  <input
                    type="checkbox"
                    checked={isRemove}
                    onchange={() => toggleFile(file)}
                    class="h-4 w-4 shrink-0"
                    title="Check to remove this copy"
                  />

                  {#if group.category === "audio"}
                    <button
                      type="button"
                      onclick={() => toggleAudioPreview(file)}
                      class="h-10 w-10 rounded-xl neu-raised flex items-center justify-center text-[#181A1E] shrink-0"
                      title={playingAudioId === file.id ? "Pause preview" : "Play audio preview"}
                    >
                      {#if playingAudioId === file.id}
                        <Pause class="h-4 w-4" />
                      {:else}
                        <Play class="h-4 w-4" />
                      {/if}
                    </button>
                  {/if}

                  {#if group.category === "image"}
                    {#if thumbnails[file.id]}
                      <img src={thumbnails[file.id]} alt={file.name} class="h-12 w-12 rounded-xl object-cover border border-white shadow-sm shrink-0" />
                    {:else}
                      <button
                        type="button"
                        onclick={() => loadThumb(file.id, file.path)}
                        class="h-12 w-12 rounded-xl neu-inset flex items-center justify-center text-[#5B616B] hover:text-[#181A1E] shrink-0"
                        title="Preview thumbnail"
                      >
                        <ImageIcon class="h-4 w-4" />
                      </button>
                    {/if}
                  {/if}

                  <div class="min-w-0">
                    <div class="flex items-center gap-2 flex-wrap">
                      <span class="text-sm font-medium truncate {isRemove ? 'line-through text-[#8A919C]' : 'text-[#181A1E]'}">
                        {file.name}
                      </span>
                      {#if !isRemove}
                        <span class="rounded-md bg-[#1C1E22] px-2 py-0.5 text-[10px] font-medium text-white">
                          Keep
                        </span>
                      {:else}
                        <span class="neu-inset rounded-md px-2 py-0.5 text-[10px] font-medium text-[#5B616B]">
                          Remove
                        </span>
                      {/if}
                      {#if file.release_year}
                        <span class="neu-raised rounded-md px-1.5 py-0.5 text-[10px] text-[#5B616B]">
                          {file.release_year} ({file.release_year < 2010 ? "Old Gen" : "New Gen"})
                        </span>
                      {/if}
                      {#if file.bitrate_kbps}
                        <span class="neu-raised rounded-md px-1.5 py-0.5 text-[10px] text-[#5B616B] tabular-nums">{file.bitrate_kbps} kbps</span>
                      {/if}
                      {#if file.width && file.height}
                        <span class="neu-raised rounded-md px-1.5 py-0.5 text-[10px] text-[#5B616B] tabular-nums">{file.width}×{file.height}</span>
                      {/if}
                      {#if file.duration_ms}
                        <span class="neu-raised rounded-md px-1.5 py-0.5 text-[10px] text-[#5B616B] tabular-nums">{formatDuration(file.duration_ms)}</span>
                      {/if}
                    </div>
                    <p class="text-xs font-mono text-[#5B616B] truncate mt-0.5">{file.path}</p>
                  </div>
                </div>

                <div class="text-right shrink-0">
                  <div class="text-xs font-semibold tabular-nums text-[#181A1E]">{formatBytes(file.size)}</div>
                  <div class="text-[11px] uppercase text-[#8A919C]">{file.extension}</div>
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

{#if confirmOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center bg-[#181A1E]/35 backdrop-blur-sm p-4">
    <div class="w-full max-w-md glass-panel rounded-2xl p-6 space-y-4">
      <div class="flex items-center gap-3">
        <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
          <ShieldAlert class="h-4 w-4" />
        </div>
        <h3 class="text-base font-semibold text-[#181A1E]">Confirm Duplicate Removal</h3>
      </div>
      <p class="text-xs text-[#5B616B] leading-relaxed">
        Remove <strong class="text-[#181A1E]">{selectedPaths.length}</strong> duplicate file(s) totaling <strong class="text-[#181A1E]">{formatBytes(selectedBytes)}</strong>
        {permanentDelete ? " permanently from disk?" : " by moving them to the Windows Recycle Bin?"}
      </p>
      <div class="flex justify-end gap-2 pt-2">
        <button
          type="button"
          onclick={() => (confirmOpen = false)}
          class="btn-glass rounded-xl px-4 py-2 text-xs font-medium"
        >
          Cancel
        </button>
        <button
          type="button"
          onclick={confirmRemoval}
          disabled={deleting}
          class="btn-primary rounded-xl px-4 py-2 text-xs font-semibold disabled:opacity-50"
        >
          {deleting ? "Removing..." : "Confirm Removal"}
        </button>
      </div>
    </div>
  </div>
{/if}
