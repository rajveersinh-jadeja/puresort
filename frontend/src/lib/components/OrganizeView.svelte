<script lang="ts">
  import { untrack } from "svelte";
  import { FolderOpen, Sparkles, FolderTree, Play, CheckCircle2, Music, Image, Film, FileText } from "lucide-svelte";
  import { executeOrganizationWithCleanup, formatBytes, pickFolders, previewOrganization, saveSettings } from "../api";
  import type { AppSettings, ExecuteMoveResponse, OrganizePlanResponse, OrganizeRules, ScannedFile } from "../types";

  let {
    settings,
    remainingFiles,
    onSettingsUpdated,
    onMovedSuccess,
  }: {
    settings: AppSettings;
    remainingFiles: ScannedFile[];
    onSettingsUpdated: (s: AppSettings) => void;
    onMovedSuccess: (res: ExecuteMoveResponse) => void;
  } = $props();

  let destinationDir = $state("");
  let rules = $state<OrganizeRules>(untrack(() => ({ ...settings.rules })));
  let planning = $state(false);
  let moving = $state(false);
  let plan = $state<OrganizePlanResponse | null>(null);
  let moveResult = $state<ExecuteMoveResponse | null>(null);
  let errorMsg = $state("");
  let previewSearch = $state("");

  async function chooseDestination() {
    const picked = await pickFolders(false);
    if (picked.length > 0) {
      destinationDir = picked[0];
      plan = null;
      moveResult = null;
    }
  }

  function syncGenLabels() {
    rules.old_gen_label = `Old Gen (Pre-${rules.old_gen_cutoff_year})`;
    rules.new_gen_label = `New Gen (${rules.old_gen_cutoff_year}+)`;
  }

  async function generatePreview() {
    if (!destinationDir) return;
    planning = true;
    errorMsg = "";
    moveResult = null;
    try {
      const updated = await saveSettings({ rules });
      onSettingsUpdated(updated);
      plan = await previewOrganization(destinationDir, remainingFiles, rules);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      planning = false;
    }
  }

  async function runMove() {
    if (!plan || plan.moves.length === 0) return;
    moving = true;
    errorMsg = "";
    try {
      const res = await executeOrganizationWithCleanup(destinationDir, plan.moves, !!rules.cleanup_empty_folders);
      moveResult = res;
      onMovedSuccess(res);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      moving = false;
    }
  }

  function buildExamplePath(eraLabel: string, decade: string, quality: string, version: string, artist: string): string {
    const parts = ["Audio"];
    if (rules.split_audio_by_era) {
      parts.push(eraLabel);
      if (rules.include_decade_folder) parts.push(decade);
    }
    if (rules.split_audio_by_quality) parts.push(quality);
    if (rules.split_audio_by_version) parts.push(version);
    if (rules.include_artist_folder) parts.push(artist);
    return parts.join(" / ");
  }

  const exampleOldGen = $derived(
    buildExamplePath(`Old Gen (Pre-${rules.old_gen_cutoff_year})`, "1990s", "Lossless", "Original", "Artist")
  );
  const exampleNewGen = $derived(
    buildExamplePath(`New Gen (${rules.old_gen_cutoff_year}+)`, "2020s", "High Quality Lossy", "Remaster", "Artist")
  );

  const sortedFolders = $derived(
    plan
      ? Object.entries(plan.summary_by_folder)
          .filter(([folder]) => !previewSearch.trim() || folder.toLowerCase().includes(previewSearch.trim().toLowerCase()))
          .sort((a, b) => a[0].localeCompare(b[0]))
      : []
  );

  const filteredMoves = $derived(
    plan
      ? plan.moves.filter(
          (m) =>
            !previewSearch.trim() ||
            m.relative_destination.toLowerCase().includes(previewSearch.trim().toLowerCase())
        )
      : []
  );

  const audioCount = $derived(remainingFiles.filter((f) => f.category === "audio").length);
  const imageCount = $derived(remainingFiles.filter((f) => f.category === "image").length);
  const videoCount = $derived(remainingFiles.filter((f) => f.category === "video").length);
  const docCount = $derived(remainingFiles.filter((f) => f.category === "document").length);
</script>

<div class="space-y-6">
  <div class="px-1">
    <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Choose Destination &amp; Organize</h1>
    <p class="mt-1 text-sm text-[#5B616B]">
      Pick where to place your {remainingFiles.length} clean file(s) and configure Old Gen vs New Gen song sorting.
    </p>
  </div>

  <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
    <div class="glass-card rounded-2xl p-4 flex items-center gap-3">
      <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
        <FileText class="h-4 w-4" />
      </div>
      <div>
        <div class="text-lg font-semibold tabular-nums text-[#181A1E]">{docCount}</div>
        <div class="text-[11px] text-[#5B616B]">Documents</div>
      </div>
    </div>
    <div class="glass-card rounded-2xl p-4 flex items-center gap-3">
      <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
        <Image class="h-4 w-4" />
      </div>
      <div>
        <div class="text-lg font-semibold tabular-nums text-[#181A1E]">{imageCount}</div>
        <div class="text-[11px] text-[#5B616B]">Images</div>
      </div>
    </div>
    <div class="glass-card rounded-2xl p-4 flex items-center gap-3">
      <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
        <Film class="h-4 w-4" />
      </div>
      <div>
        <div class="text-lg font-semibold tabular-nums text-[#181A1E]">{videoCount}</div>
        <div class="text-[11px] text-[#5B616B]">Videos</div>
      </div>
    </div>
    <div class="glass-card rounded-2xl p-4 flex items-center gap-3">
      <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
        <Music class="h-4 w-4" />
      </div>
      <div>
        <div class="text-lg font-semibold tabular-nums text-[#181A1E]">{audioCount}</div>
        <div class="text-[11px] text-[#5B616B]">Songs / Audio</div>
      </div>
    </div>
  </div>

  <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <div class="glass-panel rounded-2xl p-6 space-y-5">
      <div>
        <h2 class="text-sm font-semibold text-[#181A1E] mb-2">1. Destination Folder</h2>
        <div class="flex gap-2">
          <input
            type="text"
            readonly
            value={destinationDir}
            placeholder="Select target folder..."
            class="flex-1 neu-inset rounded-xl px-3 py-2 text-xs font-mono text-[#181A1E] placeholder:text-[#8A919C] focus:outline-none"
          />
          <button
            type="button"
            onclick={chooseDestination}
            class="btn-glass inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-medium shrink-0"
          >
            <FolderOpen class="h-4 w-4 text-[#5B616B]" />
            Browse
          </button>
        </div>
      </div>

      <div class="space-y-3 border-t border-black/8 pt-4">
        <h2 class="text-sm font-semibold text-[#181A1E]">2. Song Era &amp; Quality Rules</h2>

        <div>
          <div class="flex justify-between text-xs mb-1">
            <span class="text-[#5B616B]">Old Gen / New Gen split year</span>
            <span class="font-mono font-semibold text-[#181A1E] tabular-nums">{rules.old_gen_cutoff_year}</span>
          </div>
          <input
            type="range"
            min="1980"
            max="2024"
            bind:value={rules.old_gen_cutoff_year}
            onchange={syncGenLabels}
            class="w-full"
          />
          <div class="flex justify-between text-[11px] text-[#8A919C] mt-0.5">
            <span>Before {rules.old_gen_cutoff_year}: Old Gen</span>
            <span>{rules.old_gen_cutoff_year}+: New Gen</span>
          </div>
        </div>

        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.split_audio_by_era} />
          Separate Old Gen and New Gen folders
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.split_audio_by_quality} />
          Group by quality (Lossless / Lossy)
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.split_audio_by_version} />
          Group by version (Original / Remaster / Remix)
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.include_decade_folder} />
          Add decade subfolder (1990s, 2000s, 2020s)
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.include_artist_folder} />
          Group inside Artist folder
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.use_ai_classification} />
          <span class="inline-flex items-center gap-1">
            Use AI ({settings.active_provider}) for untagged files
            <Sparkles class="h-3.5 w-3.5 text-[#5B616B]" />
          </span>
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.rename_songs_cleanly} />
          Cleanly rename songs (Artist - Title (Year).ext)
        </label>
        <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
          <input type="checkbox" bind:checked={rules.cleanup_empty_folders} />
          Remove empty source folders after moving
        </label>

        <div class="neu-inset rounded-xl p-3 space-y-1.5 text-[11px]">
          <div class="text-[#5B616B] font-medium">Live song folder example</div>
          <div class="font-mono text-[#181A1E] truncate" title={exampleOldGen}>{exampleOldGen}</div>
          <div class="font-mono text-[#5B616B] truncate" title={exampleNewGen}>{exampleNewGen}</div>
        </div>
      </div>

      <button
        type="button"
        onclick={generatePreview}
        disabled={!destinationDir || remainingFiles.length === 0 || planning}
        class="btn-glass w-full inline-flex items-center justify-center gap-2 rounded-xl px-4 py-2.5 text-xs font-semibold disabled:opacity-40"
      >
        <FolderTree class="h-4 w-4" />
        {planning ? "Building Preview..." : "Preview Organized Structure"}
      </button>
    </div>

    <div class="lg:col-span-2 glass-panel rounded-2xl p-6 flex flex-col justify-between space-y-4">
      {#if moveResult}
        <div class="glass-card rounded-xl p-4 space-y-1.5">
          <div class="flex items-center gap-2 text-[#181A1E] font-semibold text-sm">
            <CheckCircle2 class="h-4 w-4" />
            Files Moved &amp; Organized
          </div>
          <p class="text-xs text-[#5B616B]">
            Moved <strong class="text-[#181A1E]">{moveResult.moved_count}</strong> files ({formatBytes(moveResult.moved_bytes)}) into <code class="bg-white/70 px-1.5 py-0.5 rounded text-[#181A1E]">{destinationDir}</code>.
            Batch <code class="font-mono">{moveResult.batch_id}</code> can be restored in History.
          </p>
        </div>
      {/if}

      {#if errorMsg}
        <div class="glass-card rounded-xl p-4 text-xs text-[#181A1E] border border-[#181A1E]/25">
          {errorMsg}
        </div>
      {/if}

      {#if !plan}
        <div class="flex-1 flex flex-col items-center justify-center py-16 text-center">
          <div class="h-11 w-11 rounded-2xl neu-raised flex items-center justify-center text-[#181A1E] mb-3">
            <FolderTree class="h-5 w-5" />
          </div>
          <p class="text-sm font-medium text-[#181A1E]">Preview Pending</p>
          <p class="text-xs text-[#5B616B] mt-1 max-w-md leading-relaxed">
            Select a destination folder and click <strong>Preview Organized Structure</strong> to review where every document, photo, video, and song will go.
          </p>
        </div>
      {:else}
        <div class="space-y-4 flex-1 overflow-hidden flex flex-col">
          <div class="flex flex-wrap items-center justify-between gap-2 border-b border-black/8 pb-3">
            <div class="text-xs text-[#5B616B]">
              <strong class="text-[#181A1E]">{plan.total_files}</strong> files ({formatBytes(plan.total_bytes)}) across <strong class="text-[#181A1E]">{Object.keys(plan.summary_by_folder).length}</strong> folders
              {#if plan.ai_enriched > 0}
                <span class="ml-2 neu-raised rounded-md px-2 py-0.5 text-[#181A1E]">{plan.ai_enriched} AI-classified</span>
              {/if}
            </div>
            <div class="flex items-center gap-2">
              <input
                type="text"
                bind:value={previewSearch}
                placeholder="Filter folders..."
                class="neu-inset rounded-xl px-3 py-1.5 text-xs text-[#181A1E] placeholder:text-[#8A919C] focus:outline-none w-40"
              />
              <button
                type="button"
                onclick={runMove}
                disabled={moving || plan.total_files === 0}
                class="btn-primary inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-semibold disabled:opacity-40"
              >
                <Play class="h-3.5 w-3.5 fill-current" />
                {moving ? "Moving Files..." : "Move & Organize All"}
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-2.5 max-h-80 overflow-y-auto pr-1">
            {#each sortedFolders as [folder, count]}
              <div class="neu-inset rounded-xl px-3.5 py-2.5 flex items-center justify-between gap-2 text-xs">
                <span class="font-mono text-[#181A1E] truncate" title={folder}>{folder}</span>
                <span class="neu-raised rounded-md px-2 py-0.5 font-semibold tabular-nums text-[#181A1E] shrink-0">{count}</span>
              </div>
            {/each}
          </div>

          <div class="border-t border-black/8 pt-3">
            <h3 class="text-xs font-medium text-[#5B616B] mb-2">Sample Destination Paths</h3>
            <div class="space-y-1.5 max-h-44 overflow-y-auto text-[11px] font-mono">
              {#each filteredMoves.slice(0, 30) as mv}
                <div class="flex items-center justify-between gap-3 rounded-lg bg-white/45 px-3 py-1.5">
                  <span class="text-[#181A1E] truncate">{mv.relative_destination}</span>
                  {#if mv.audio_info}
                    <span class="shrink-0 text-[#5B616B]">
                      {mv.audio_info.era === "old_gen" ? "Old Gen" : "New Gen"} / {mv.audio_info.version} / {mv.audio_info.quality_tier}
                    </span>
                  {/if}
                </div>
              {/each}
            </div>
          </div>
        </div>
      {/if}
    </div>
  </div>
</div>
