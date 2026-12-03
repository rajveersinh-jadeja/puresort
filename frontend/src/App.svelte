<script lang="ts">
  import {
    LayoutDashboard,
    Search,
    CopyCheck,
    FolderInput,
    HardDrive,
    FileSearch,
    History,
    Shield,
    Clock,
    Settings as SettingsIcon,
    Layers,
  } from "lucide-svelte";
  import { onMount } from "svelte";
  import { getSettings } from "./lib/api";
  import AutomationView from "./lib/components/AutomationView.svelte";
  import DuplicatesView from "./lib/components/DuplicatesView.svelte";
  import FileSearchView from "./lib/components/FileSearchView.svelte";
  import HistoryView from "./lib/components/HistoryView.svelte";
  import OrganizeView from "./lib/components/OrganizeView.svelte";
  import OverviewView from "./lib/components/OverviewView.svelte";
  import QuarantineView from "./lib/components/QuarantineView.svelte";
  import ScanView from "./lib/components/ScanView.svelte";
  import SettingsView from "./lib/components/SettingsView.svelte";
  import SetupModal from "./lib/components/SetupModal.svelte";
  import StorageAnalyzerView from "./lib/components/StorageAnalyzerView.svelte";
  import type { AppSettings, ScanResult, ScannedFile } from "./lib/types";

  type Tab =
    | "overview"
    | "scan"
    | "duplicates"
    | "organize"
    | "storage"
    | "search"
    | "history"
    | "quarantine"
    | "automation"
    | "settings";

  let activeTab = $state<Tab>("overview");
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

<div class="min-h-screen flex p-4 gap-4">
  <aside class="w-60 shrink-0 glass-panel rounded-2xl p-4 flex flex-col justify-between">
    <div class="space-y-5">
      <div class="flex items-center gap-3 px-2 pt-1">
        <div class="h-9 w-9 rounded-xl neu-raised flex items-center justify-center text-[#181A1E]">
          <Layers class="h-4 w-4" />
        </div>
        <div>
          <div class="font-semibold text-sm tracking-tight text-[#181A1E]">PureSort</div>
          <div class="text-[11px] text-[#5B616B]">Desktop</div>
        </div>
      </div>

      <nav class="space-y-1">
        <button
          type="button"
          onclick={() => (activeTab = "overview")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'overview'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <LayoutDashboard class="h-4 w-4" />
          Overview
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "scan")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'scan'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <Search class="h-4 w-4" />
          Smart Scan
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "duplicates")}
          class="w-full flex items-center justify-between rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'duplicates'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <span class="flex items-center gap-2.5">
            <CopyCheck class="h-4 w-4" />
            Duplicates
          </span>
          {#if pendingDupGroups > 0}
            <span class="rounded-md px-1.5 py-0.5 text-[10px] tabular-nums {activeTab === 'duplicates' ? 'bg-white/20 text-white' : 'bg-[#181A1E]/10 text-[#181A1E]'}">
              {pendingDupGroups}
            </span>
          {/if}
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "organize")}
          class="w-full flex items-center justify-between rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'organize'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <span class="flex items-center gap-2.5">
            <FolderInput class="h-4 w-4" />
            Organizer
          </span>
          {#if scanResult}
            <span class="text-[10px] tabular-nums opacity-75">{remainingFiles.length}</span>
          {/if}
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "storage")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'storage'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <HardDrive class="h-4 w-4" />
          Storage Analyzer
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "search")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'search'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <FileSearch class="h-4 w-4" />
          File Search
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "history")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'history'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <History class="h-4 w-4" />
          History
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "quarantine")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'quarantine'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <Shield class="h-4 w-4" />
          Quarantine
        </button>

        <button
          type="button"
          onclick={() => (activeTab = "automation")}
          class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'automation'
            ? 'bg-[#1C1E22] text-white shadow-sm'
            : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
        >
          <Clock class="h-4 w-4" />
          Automation
        </button>
      </nav>
    </div>

    <div class="space-y-2 border-t border-black/8 pt-3">
      <button
        type="button"
        onclick={() => (activeTab = "settings")}
        class="w-full flex items-center gap-2.5 rounded-xl px-3 py-2 text-xs font-medium transition-colors {activeTab === 'settings'
          ? 'bg-[#1C1E22] text-white shadow-sm'
          : 'text-[#5B616B] hover:bg-white/45 hover:text-[#181A1E]'}"
      >
        <SettingsIcon class="h-4 w-4" />
        Settings
      </button>
      <div class="px-3 text-[11px] text-[#8A919C] truncate">{activeProviderLabel()}</div>
    </div>
  </aside>

  <main class="flex-1 overflow-y-auto px-2 py-2">
    <div class="mx-auto max-w-6xl">
      {#if activeTab === "overview"}
        <OverviewView
          {scanResult}
          deletedCount={deletedPaths.size}
          onNavigate={(t) => (activeTab = t as Tab)}
        />
      {:else if activeTab === "scan"}
        <ScanView onScanComplete={handleScanComplete} />
      {:else if activeTab === "duplicates"}
        {#if scanResult}
          <DuplicatesView
            {scanResult}
            onRemovedAndProceed={(removed) => handleRemovedAndProceed(removed)}
          />
        {:else}
          <div class="glass-panel rounded-2xl p-12 text-center space-y-3">
            <CopyCheck class="h-8 w-8 mx-auto text-[#5B616B]" />
            <p class="text-sm font-medium text-[#181A1E]">No Scan Results Yet</p>
            <p class="text-xs text-[#5B616B]">Run a Smart Scan first to review duplicates.</p>
            <button type="button" onclick={() => (activeTab = "scan")} class="btn-primary rounded-xl px-4 py-2 text-xs font-semibold">
              Go to Smart Scan
            </button>
          </div>
        {/if}
      {:else if activeTab === "organize"}
        {#if scanResult && settings}
          <OrganizeView
            {settings}
            {remainingFiles}
            onSettingsUpdated={(s) => (settings = s)}
            onMovedSuccess={() => (activeTab = "history")}
          />
        {:else}
          <div class="glass-panel rounded-2xl p-12 text-center space-y-3">
            <FolderInput class="h-8 w-8 mx-auto text-[#5B616B]" />
            <p class="text-sm font-medium text-[#181A1E]">Nothing Queued to Organize</p>
            <p class="text-xs text-[#5B616B]">Run a Smart Scan first to select files to organize.</p>
            <button type="button" onclick={() => (activeTab = "scan")} class="btn-primary rounded-xl px-4 py-2 text-xs font-semibold">
              Go to Smart Scan
            </button>
          </div>
        {/if}
      {:else if activeTab === "storage"}
        <StorageAnalyzerView {scanResult} cutoffYear={settings?.rules.old_gen_cutoff_year ?? 2010} />
      {:else if activeTab === "search"}
        <FileSearchView {scanResult} />
      {:else if activeTab === "history"}
        <HistoryView />
      {:else if activeTab === "quarantine"}
        <QuarantineView />
      {:else if activeTab === "automation"}
        <AutomationView />
      {:else if activeTab === "settings" && settings}
        <SettingsView {settings} onSaved={(updated) => (settings = updated)} />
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
