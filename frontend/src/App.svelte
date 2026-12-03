<script lang="ts">
  import { Search, CopyCheck, FolderInput, History, KeyRound, Layers } from "lucide-svelte";
  import { onMount } from "svelte";
  import { formatBytes, getSettings } from "./lib/api";
  import DuplicatesView from "./lib/components/DuplicatesView.svelte";
  import HistoryView from "./lib/components/HistoryView.svelte";
  import OrganizeView from "./lib/components/OrganizeView.svelte";
  import ScanView from "./lib/components/ScanView.svelte";
  import SetupModal from "./lib/components/SetupModal.svelte";
  import type { AppSettings, ScanResult, ScannedFile } from "./lib/types";

  type Tab = "scan" | "duplicates" | "organize" | "history";

  let activeTab = $state<Tab>("scan");
  let settings = $state<AppSettings | null>(null);
  let showSetupModal = $state(false);
  let isFirstSetup = $state(false);
  let scanResult = $state<ScanResult | null>(null);
  let deletedPaths = $state<Set<string>>(new Set());

  onMount(async () => {
    try {
      const s = await getSettings();
      settings = s;
      if (!s.first_setup_done) {
        isFirstSetup = true;
        showSetupModal = true;
      }
    } catch (e) {
      console.error("Failed loading settings:", e);
    }
  });

  function handleScanComplete(res: ScanResult) {
    scanResult = res;
    deletedPaths = new Set();
    activeTab = res.duplicate_groups.length > 0 ? "duplicates" : "organize";
  }

  function handleRemovedAndProceed(removed: Set<string>) {
    deletedPaths = new Set(removed);
    activeTab = "organize";
  }

  const remainingFiles = $derived<ScannedFile[]>(
    scanResult ? scanResult.all_files.filter((f) => !deletedPaths.has(f.path)) : []
  );

  const pendingDupGroups = $derived(
    scanResult
      ? scanResult.duplicate_groups.filter(
          (g) => g.files.filter((f) => !deletedPaths.has(f.path)).length >= 2
        ).length
      : 0
  );

  const activeProviderLabel = $derived(() => {
    if (!settings) return "Loading...";
    const p = settings.active_provider;
    const hasKey = !!settings.providers?.[p]?.has_key;
    const names = { gemini: "Gemini", grok: "Grok", nvidia_nim: "NVIDIA NIM" };
    return hasKey ? `${names[p]} Ready` : `${names[p]} Offline`;
  });
</script>

<div class="min-h-screen flex flex-col">
  <header class="sticky top-0 z-30 px-6 pt-5 pb-3">
    <div class="mx-auto max-w-6xl glass-panel rounded-2xl px-4 py-2.5 flex flex-wrap items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
          <Layers class="h-4 w-4" />
        </div>
        <div>
          <div class="font-semibold text-sm tracking-tight text-[#181A1E]">PureSort</div>
          <div class="text-[11px] text-[#5B616B]">Duplicate Finder &amp; Organizer</div>
        </div>
      </div>

      <nav class="flex flex-wrap items-center gap-1.5 neu-inset rounded-xl p-1">
        <button
          type="button"
          onclick={() => (activeTab = "scan")}
          class="inline-flex items-center gap-2 rounded-lg px-3.5 py-1.5 text-xs font-medium transition-colors {activeTab === 'scan'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:text-[#181A1E]'}"
        >
          <Search class="h-3.5 w-3.5" />
          1. Scan
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "duplicates")}
          disabled={!scanResult}
          class="inline-flex items-center gap-2 rounded-lg px-3.5 py-1.5 text-xs font-medium transition-colors disabled:opacity-35 {activeTab === 'duplicates'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:text-[#181A1E]'}"
        >
          <CopyCheck class="h-3.5 w-3.5" />
          2. Duplicates
          {#if pendingDupGroups > 0}
            <span class="rounded-md px-1.5 py-0.5 text-[10px] tabular-nums {activeTab === 'duplicates' ? 'bg-white/20 text-white' : 'bg-[#181A1E]/10 text-[#181A1E]'}">
              {pendingDupGroups}
            </span>
          {/if}
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "organize")}
          disabled={!scanResult}
          class="inline-flex items-center gap-2 rounded-lg px-3.5 py-1.5 text-xs font-medium transition-colors disabled:opacity-35 {activeTab === 'organize'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:text-[#181A1E]'}"
        >
          <FolderInput class="h-3.5 w-3.5" />
          3. Organize
          {#if scanResult}
            <span class="rounded-md px-1.5 py-0.5 text-[10px] tabular-nums {activeTab === 'organize' ? 'bg-white/20 text-white' : 'bg-[#181A1E]/10 text-[#181A1E]'}">
              {remainingFiles.length}
            </span>
          {/if}
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "history")}
          class="inline-flex items-center gap-2 rounded-lg px-3.5 py-1.5 text-xs font-medium transition-colors {activeTab === 'history'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:text-[#181A1E]'}"
        >
          <History class="h-3.5 w-3.5" />
          4. History
        </button>
      </nav>

      <div class="flex items-center gap-3">
        {#if scanResult}
          <span class="hidden xl:inline-block text-[11px] text-[#5B616B] tabular-nums">
            {scanResult.total_files} files ({formatBytes(scanResult.total_bytes)})
          </span>
        {/if}
        <button
          type="button"
          onclick={() => {
            isFirstSetup = false;
            showSetupModal = true;
          }}
          class="btn-glass inline-flex items-center gap-2 rounded-xl px-3.5 py-2 text-xs font-medium"
        >
          <KeyRound class="h-3.5 w-3.5 text-[#5B616B]" />
          <span>{activeProviderLabel()}</span>
        </button>
      </div>
    </div>
  </header>

  <main class="flex-1 px-6 pb-10 pt-3">
    <div class="mx-auto max-w-6xl">
      {#if activeTab === "scan"}
        <ScanView onScanComplete={handleScanComplete} />
      {:else if activeTab === "duplicates" && scanResult}
        <DuplicatesView
          {scanResult}
          onRemovedAndProceed={(removed) => handleRemovedAndProceed(removed)}
        />
      {:else if activeTab === "organize" && scanResult && settings}
        <OrganizeView
          {settings}
          {remainingFiles}
          onSettingsUpdated={(s) => (settings = s)}
          onMovedSuccess={() => (activeTab = "history")}
        />
      {:else if activeTab === "history"}
        <HistoryView />
      {/if}
    </div>
  </main>
</div>

{#if showSetupModal && settings}
  <SetupModal
    {settings}
    {isFirstSetup}
    onClose={() => (showSetupModal = false)}
    onSaved={(updated) => {
      settings = updated;
      isFirstSetup = false;
    }}
  />
{/if}
