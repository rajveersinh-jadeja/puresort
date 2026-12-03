<script lang="ts">
  import { onMount } from "svelte";
  import { Search, CopyCheck, FolderInput, Shield, Clock, HardDrive, ArrowRight } from "lucide-svelte";
  import { formatBytes, getOverview } from "../api";
  import type { OverviewStats, ScanResult } from "../types";

  let {
    scanResult,
    deletedCount,
    onNavigate,
  }: {
    scanResult: ScanResult | null;
    deletedCount: number;
    onNavigate: (tab: string) => void;
  } = $props();

  let stats = $state<OverviewStats | null>(null);

  onMount(async () => {
    try {
      stats = await getOverview();
    } catch {
      // Ignore if sidecar not ready yet
    }
  });

  const categoryTotals = $derived(() => {
    const out = { document: 0, image: 0, video: 0, audio: 0 };
    if (!scanResult) return out;
    for (const f of scanResult.all_files) {
      if (f.category in out) {
        out[f.category as keyof typeof out] += f.size;
      }
    }
    return out;
  });

  const totalBytes = $derived(scanResult?.total_bytes ?? 0);
</script>

<div class="space-y-6">
  <div class="px-1 flex flex-wrap items-center justify-between gap-4">
    <div>
      <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Overview</h1>
      <p class="mt-1 text-sm text-[#5B616B]">
        Workspace summary across scans, duplicates, quarantine, and automated folders.
      </p>
    </div>
    <button
      type="button"
      onclick={() => onNavigate("scan")}
      class="btn-primary inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-xs font-semibold"
    >
      <Search class="h-3.5 w-3.5" />
      New Smart Scan
    </button>
  </div>

  <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
    <div class="glass-panel rounded-2xl p-5">
      <div class="flex items-center justify-between text-xs text-[#5B616B]">
        <span>Indexed Files</span>
        <HardDrive class="h-4 w-4" />
      </div>
      <div class="mt-2 text-2xl font-semibold tabular-nums text-[#181A1E]">
        {scanResult ? scanResult.total_files : 0}
      </div>
      <div class="mt-1 text-[11px] text-[#8A919C] tabular-nums">
        {scanResult ? formatBytes(scanResult.total_bytes) : "No scan yet"}
      </div>
    </div>

    <div class="glass-panel rounded-2xl p-5">
      <div class="flex items-center justify-between text-xs text-[#5B616B]">
        <span>Duplicate Groups</span>
        <CopyCheck class="h-4 w-4" />
      </div>
      <div class="mt-2 text-2xl font-semibold tabular-nums text-[#181A1E]">
        {scanResult ? scanResult.duplicate_groups.length : 0}
      </div>
      <div class="mt-1 text-[11px] text-[#8A919C] tabular-nums">
        {deletedCount} removed this session
      </div>
    </div>

    <div class="glass-panel rounded-2xl p-5">
      <div class="flex items-center justify-between text-xs text-[#5B616B]">
        <span>Quarantine Vault</span>
        <Shield class="h-4 w-4" />
      </div>
      <div class="mt-2 text-2xl font-semibold tabular-nums text-[#181A1E]">
        {stats ? stats.quarantined_count : 0}
      </div>
      <div class="mt-1 text-[11px] text-[#8A919C] tabular-nums">
        {stats ? formatBytes(stats.quarantined_bytes) : "0 B"} held safely
      </div>
    </div>

    <div class="glass-panel rounded-2xl p-5">
      <div class="flex items-center justify-between text-xs text-[#5B616B]">
        <span>Active Watchers</span>
        <Clock class="h-4 w-4" />
      </div>
      <div class="mt-2 text-2xl font-semibold tabular-nums text-[#181A1E]">
        {stats ? stats.active_rules_count : 0}
      </div>
      <div class="mt-1 text-[11px] text-[#8A919C] tabular-nums">
        {stats ? `${stats.total_moved_files} files organized` : "0 files organized"}
      </div>
    </div>
  </div>

  <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <div class="lg:col-span-2 glass-panel rounded-2xl p-6 space-y-4">
      <div class="flex items-center justify-between">
        <h2 class="text-sm font-semibold text-[#181A1E]">Storage Distribution</h2>
        <button
          type="button"
          onclick={() => onNavigate("storage")}
          class="text-xs text-[#5B616B] hover:text-[#181A1E] inline-flex items-center gap-1"
        >
          Open Storage Analyzer
          <ArrowRight class="h-3 w-3" />
        </button>
      </div>

      {#if !scanResult || totalBytes === 0}
        <div class="neu-inset rounded-xl p-8 text-center text-xs text-[#5B616B]">
          Run a Smart Scan to see storage distribution across Documents, Images, Videos, and Audio.
        </div>
      {:else}
        {@const totals = categoryTotals()}
        <div class="space-y-3">
          {#each ([
            ["Documents", totals.document],
            ["Images", totals.image],
            ["Videos", totals.video],
            ["Audio / Songs", totals.audio],
          ] as [string, number][]) as [label, bytes]}
            {@const pct = totalBytes > 0 ? Math.round((bytes / totalBytes) * 100) : 0}
            <div class="space-y-1">
              <div class="flex justify-between text-xs">
                <span class="text-[#181A1E] font-medium">{label}</span>
                <span class="tabular-nums text-[#5B616B]">{formatBytes(bytes)} ({pct}%)</span>
              </div>
              <div class="h-2 w-full rounded-full neu-inset overflow-hidden p-0.5">
                <div class="h-full rounded-full bg-[#1C1E22]" style="width: {pct}%"></div>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>

    <div class="glass-panel rounded-2xl p-6 space-y-3">
      <h2 class="text-sm font-semibold text-[#181A1E]">Quick Actions</h2>
      <button
        type="button"
        onclick={() => onNavigate("scan")}
        class="btn-glass w-full flex items-center justify-between rounded-xl px-4 py-3 text-xs font-medium"
      >
        <span class="flex items-center gap-2.5"><Search class="h-4 w-4" /> Run Smart Scan</span>
        <ArrowRight class="h-3.5 w-3.5 text-[#5B616B]" />
      </button>
      <button
        type="button"
        onclick={() => onNavigate("duplicates")}
        disabled={!scanResult}
        class="btn-glass w-full flex items-center justify-between rounded-xl px-4 py-3 text-xs font-medium disabled:opacity-40"
      >
        <span class="flex items-center gap-2.5"><CopyCheck class="h-4 w-4" /> Review Duplicates</span>
        <ArrowRight class="h-3.5 w-3.5 text-[#5B616B]" />
      </button>
      <button
        type="button"
        onclick={() => onNavigate("organize")}
        disabled={!scanResult}
        class="btn-glass w-full flex items-center justify-between rounded-xl px-4 py-3 text-xs font-medium disabled:opacity-40"
      >
        <span class="flex items-center gap-2.5"><FolderInput class="h-4 w-4" /> Organize Files</span>
        <ArrowRight class="h-3.5 w-3.5 text-[#5B616B]" />
      </button>
      <button
        type="button"
        onclick={() => onNavigate("quarantine")}
        class="btn-glass w-full flex items-center justify-between rounded-xl px-4 py-3 text-xs font-medium"
      >
        <span class="flex items-center gap-2.5"><Shield class="h-4 w-4" /> Inspect Quarantine</span>
        <ArrowRight class="h-3.5 w-3.5 text-[#5B616B]" />
      </button>
    </div>
  </div>
</div>
