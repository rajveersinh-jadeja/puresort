<script lang="ts">
  import { FolderPlus, Trash2, Play, Square, FileText, Image, Film, Music, SlidersHorizontal } from "lucide-svelte";
  import { onMount } from "svelte";
  import { cancelScan, onScanProgress, pickFolders, startScan } from "../api";
  import type { MediaCategory, ScanProgressEvent, ScanResult } from "../types";

  let {
    onScanComplete,
  }: {
    onScanComplete: (result: ScanResult) => void;
  } = $props();

  let selectedRoots = $state<string[]>([]);
  let categories = $state<Record<MediaCategory, boolean>>({
    document: true,
    image: true,
    video: true,
    audio: true,
    other: false,
  });
  let enablePerceptualImages = $state(true);
  let enableSmartAudio = $state(true);
  let enableSmartVideo = $state(true);
  let hammingThreshold = $state(6);

  let scanning = $state(false);
  let scanError = $state("");
  let progress = $state<ScanProgressEvent | null>(null);

  onMount(() => {
    let unlisten: (() => void) | undefined;
    onScanProgress((evt) => {
      progress = evt;
    }).then((fn) => {
      unlisten = fn;
    });
    return () => {
      unlisten?.();
    };
  });

  async function addFolders() {
    const picked = await pickFolders(true);
    for (const p of picked) {
      if (!selectedRoots.includes(p)) {
        selectedRoots = [...selectedRoots, p];
      }
    }
  }

  function removeFolder(path: string) {
    selectedRoots = selectedRoots.filter((r) => r !== path);
  }

  async function runScan() {
    if (selectedRoots.length === 0) return;
    scanning = true;
    scanError = "";
    progress = {
      stage: "starting",
      message: "Preparing parallel file scan...",
      scanned_files: 0,
      total_files: 0,
      duplicates_found: 0,
    };

    const chosenCats = (Object.entries(categories) as [MediaCategory, boolean][])
      .filter(([, enabled]) => enabled)
      .map(([cat]) => cat);

    try {
      const res = await startScan({
        roots: selectedRoots,
        categories: chosenCats,
        enable_perceptual_images: enablePerceptualImages,
        enable_smart_audio: enableSmartAudio,
        enable_smart_video: enableSmartVideo,
        image_hamming_threshold: hammingThreshold,
      });
      onScanComplete(res);
    } catch (e) {
      scanError = String(e);
    } finally {
      scanning = false;
    }
  }

  const pct = $derived(
    progress && progress.total_files > 0
      ? Math.min(100, Math.round((progress.scanned_files / progress.total_files) * 100))
      : 0
  );

  const selectedCategoryCount = $derived(
    Object.entries(categories).filter(([k, v]) => k !== "other" && v).length
  );
</script>

<div class="space-y-6">
  <div class="px-1">
    <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Select Folders to Scan</h1>
    <p class="mt-1 text-sm text-[#5B616B]">
      Choose folders or drives to inspect for duplicate documents, photos, videos, and songs.
    </p>
  </div>

  <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <div class="lg:col-span-2 glass-panel rounded-2xl p-6 space-y-5">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="text-sm font-semibold text-[#181A1E]">Source Locations</h2>
          <p class="text-xs text-[#5B616B] mt-0.5">
            {selectedRoots.length === 0 ? "No folders selected" : `${selectedRoots.length} location(s) queued`}
          </p>
        </div>
        <button
          type="button"
          onclick={addFolders}
          disabled={scanning}
          class="btn-glass inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-medium disabled:opacity-40"
        >
          <FolderPlus class="h-4 w-4 text-[#5B616B]" />
          Add Folders
        </button>
      </div>

      {#if selectedRoots.length === 0}
        <button
          type="button"
          onclick={addFolders}
          class="w-full neu-inset rounded-2xl py-12 text-center hover:opacity-90 transition-opacity"
        >
          <div class="mx-auto mb-3 h-11 w-11 rounded-2xl neu-raised flex items-center justify-center text-[#181A1E]">
            <FolderPlus class="h-5 w-5" />
          </div>
          <p class="text-sm font-medium text-[#181A1E]">Click to choose folders or drives</p>
          <p class="text-xs text-[#5B616B] mt-1">
            Add Downloads, Pictures, Music, Documents, or entire drives.
          </p>
        </button>
      {:else}
        <ul class="space-y-2 max-h-56 overflow-y-auto pr-1">
          {#each selectedRoots as root}
            <li class="flex items-center justify-between neu-inset rounded-xl px-4 py-2.5 text-xs">
              <span class="font-mono text-[#181A1E] truncate">{root}</span>
              <button
                type="button"
                onclick={() => removeFolder(root)}
                disabled={scanning}
                class="text-[#5B616B] hover:text-[#181A1E] p-1 transition-colors"
                aria-label="Remove folder"
              >
                <Trash2 class="h-4 w-4" />
              </button>
            </li>
          {/each}
        </ul>
      {/if}

      <div class="pt-3 border-t border-black/8">
        <div class="flex items-center justify-between mb-3">
          <h3 class="text-xs font-medium text-[#5B616B]">File types to include</h3>
          <span class="text-[11px] text-[#8A919C] tabular-nums">{selectedCategoryCount} of 4 active</span>
        </div>
        <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <label class="flex items-center gap-2.5 rounded-xl px-3.5 py-2.5 cursor-pointer transition-colors {categories.document ? 'neu-raised' : 'neu-inset opacity-70'}">
            <input type="checkbox" bind:checked={categories.document} />
            <FileText class="h-4 w-4 text-[#181A1E]" />
            <span class="text-xs font-medium text-[#181A1E]">Documents</span>
          </label>
          <label class="flex items-center gap-2.5 rounded-xl px-3.5 py-2.5 cursor-pointer transition-colors {categories.image ? 'neu-raised' : 'neu-inset opacity-70'}">
            <input type="checkbox" bind:checked={categories.image} />
            <Image class="h-4 w-4 text-[#181A1E]" />
            <span class="text-xs font-medium text-[#181A1E]">Images</span>
          </label>
          <label class="flex items-center gap-2.5 rounded-xl px-3.5 py-2.5 cursor-pointer transition-colors {categories.video ? 'neu-raised' : 'neu-inset opacity-70'}">
            <input type="checkbox" bind:checked={categories.video} />
            <Film class="h-4 w-4 text-[#181A1E]" />
            <span class="text-xs font-medium text-[#181A1E]">Videos</span>
          </label>
          <label class="flex items-center gap-2.5 rounded-xl px-3.5 py-2.5 cursor-pointer transition-colors {categories.audio ? 'neu-raised' : 'neu-inset opacity-70'}">
            <input type="checkbox" bind:checked={categories.audio} />
            <Music class="h-4 w-4 text-[#181A1E]" />
            <span class="text-xs font-medium text-[#181A1E]">Audio</span>
          </label>
        </div>
      </div>
    </div>

    <div class="glass-panel rounded-2xl p-6 flex flex-col justify-between space-y-5">
      <div class="space-y-4">
        <div class="flex items-center gap-2">
          <SlidersHorizontal class="h-4 w-4 text-[#5B616B]" />
          <h2 class="text-sm font-semibold text-[#181A1E]">Matching Options</h2>
        </div>

        <label class="flex items-start gap-2.5 text-xs cursor-pointer">
          <input type="checkbox" bind:checked={enablePerceptualImages} class="mt-0.5" />
          <div>
            <div class="font-medium text-[#181A1E]">Similar Photos</div>
            <div class="text-[#5B616B] mt-0.5 leading-relaxed">
              Detects resized or recompressed copies of the same photo.
            </div>
          </div>
        </label>

        {#if enablePerceptualImages}
          <div class="pl-6 space-y-1.5">
            <div class="flex justify-between text-[11px] text-[#5B616B]">
              <span>Visual tolerance</span>
              <span class="tabular-nums font-medium text-[#181A1E]">{hammingThreshold} bits</span>
            </div>
            <input type="range" min="2" max="12" bind:value={hammingThreshold} class="w-full" />
          </div>
        {/if}

        <label class="flex items-start gap-2.5 text-xs cursor-pointer">
          <input type="checkbox" bind:checked={enableSmartAudio} class="mt-0.5" />
          <div>
            <div class="font-medium text-[#181A1E]">Same Song Across Formats</div>
            <div class="text-[#5B616B] mt-0.5 leading-relaxed">
              Matches MP3, FLAC, and M4A copies of the same track.
            </div>
          </div>
        </label>

        <label class="flex items-start gap-2.5 text-xs cursor-pointer">
          <input type="checkbox" bind:checked={enableSmartVideo} class="mt-0.5" />
          <div>
            <div class="font-medium text-[#181A1E]">Similar Videos</div>
            <div class="text-[#5B616B] mt-0.5 leading-relaxed">
              Matches duplicate videos by sample fingerprint and duration.
            </div>
          </div>
        </label>
      </div>

      <div class="pt-4 border-t border-black/8">
        {#if !scanning}
          <button
            type="button"
            onclick={runScan}
            disabled={selectedRoots.length === 0 || selectedCategoryCount === 0}
            class="btn-primary w-full inline-flex items-center justify-center gap-2 rounded-xl px-4 py-3 text-xs font-semibold disabled:opacity-40"
          >
            <Play class="h-3.5 w-3.5 fill-current" />
            Start Scan
          </button>
        {:else}
          <button
            type="button"
            onclick={() => cancelScan()}
            class="btn-glass w-full inline-flex items-center justify-center gap-2 rounded-xl px-4 py-3 text-xs font-semibold"
          >
            <Square class="h-3.5 w-3.5 fill-current" />
            Stop Scan
          </button>
        {/if}
      </div>
    </div>
  </div>

  {#if scanning || progress}
    <div class="glass-card rounded-2xl p-5 space-y-2.5">
      <div class="flex items-center justify-between text-xs">
        <span class="font-medium text-[#181A1E]">{progress?.message ?? "Scanning..."}</span>
        <span class="tabular-nums font-semibold text-[#181A1E]">{pct}%</span>
      </div>
      <div class="h-2.5 w-full rounded-full neu-inset overflow-hidden p-0.5">
        <div class="h-full rounded-full bg-[#1C1E22] transition-[width] duration-200" style="width: {pct}%"></div>
      </div>
    </div>
  {/if}

  {#if scanError}
    <div class="glass-card rounded-2xl p-4 text-xs text-[#181A1E] border border-[#181A1E]/25">
      {scanError}
    </div>
  {/if}
</div>
