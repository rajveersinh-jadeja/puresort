<script lang="ts">
  import { onMount } from "svelte";
  import { Shield, RotateCcw, Trash2, RefreshCw } from "lucide-svelte";
  import { formatBytes, quarantineList, quarantinePurge, quarantineRestore } from "../api";
  import type { QuarantineItem } from "../types";

  let items = $state<QuarantineItem[]>([]);
  let selected = $state<Record<string, boolean>>({});
  let loading = $state(false);
  let working = $state(false);
  let message = $state("");
  let errorMsg = $state("");

  async function refresh() {
    loading = true;
    errorMsg = "";
    try {
      const res = await quarantineList();
      items = res.items ?? [];
      selected = {};
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  onMount(refresh);

  const selectedIds = $derived(
    items.filter((it) => selected[it.id]).map((it) => it.id)
  );

  function toggleAll(checked: boolean) {
    const next: Record<string, boolean> = {};
    for (const it of items) next[it.id] = checked;
    selected = next;
  }

  async function handleRestore() {
    if (selectedIds.length === 0) return;
    working = true;
    message = "";
    errorMsg = "";
    try {
      const res = await quarantineRestore(selectedIds);
      message = `Restored ${res.processed_count} file(s) back to their original paths.`;
      await refresh();
    } catch (e) {
      errorMsg = String(e);
    } finally {
      working = false;
    }
  }

  async function handlePurge() {
    if (selectedIds.length === 0) return;
    working = true;
    message = "";
    errorMsg = "";
    try {
      const res = await quarantinePurge(selectedIds);
      message = `Permanently purged ${res.processed_count} file(s) (${formatBytes(res.total_bytes)} freed).`;
      await refresh();
    } catch (e) {
      errorMsg = String(e);
    } finally {
      working = false;
    }
  }
</script>

<div class="space-y-5">
  <div class="flex flex-wrap items-center justify-between gap-4 px-1">
    <div>
      <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Quarantine Vault</h1>
      <p class="mt-1 text-sm text-[#5B616B]">
        Safely isolated duplicates and large files. Restore them anytime or purge permanently.
      </p>
    </div>
    <button
      type="button"
      onclick={refresh}
      disabled={loading}
      class="btn-glass inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-medium"
    >
      <RefreshCw class="h-3.5 w-3.5 {loading ? 'animate-spin' : ''}" />
      Refresh
    </button>
  </div>

  {#if message}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E]">{message}</div>
  {/if}
  {#if errorMsg}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E] border border-[#181A1E]/25">{errorMsg}</div>
  {/if}

  {#if items.length === 0}
    <div class="glass-panel rounded-2xl p-12 text-center">
      <div class="mx-auto mb-3 h-11 w-11 rounded-2xl neu-raised flex items-center justify-center text-[#181A1E]">
        <Shield class="h-5 w-5" />
      </div>
      <p class="text-sm font-medium text-[#181A1E]">Quarantine is Empty</p>
      <p class="text-xs text-[#5B616B] mt-1">Files moved to Quarantine from Duplicates or Storage Analyzer appear here.</p>
    </div>
  {:else}
    <div class="glass-panel rounded-2xl p-4 flex flex-wrap items-center justify-between gap-3">
      <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
        <input
          type="checkbox"
          checked={selectedIds.length === items.length && items.length > 0}
          onchange={(e) => toggleAll((e.currentTarget as HTMLInputElement).checked)}
        />
        Select all ({items.length})
      </label>

      <div class="flex items-center gap-2.5">
        <button
          type="button"
          onclick={handleRestore}
          disabled={selectedIds.length === 0 || working}
          class="btn-glass inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-medium disabled:opacity-35"
        >
          <RotateCcw class="h-3.5 w-3.5" />
          Restore ({selectedIds.length})
        </button>
        <button
          type="button"
          onclick={handlePurge}
          disabled={selectedIds.length === 0 || working}
          class="btn-primary inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-semibold disabled:opacity-35"
        >
          <Trash2 class="h-3.5 w-3.5" />
          Purge Permanently
        </button>
      </div>
    </div>

    <div class="glass-panel rounded-2xl divide-y divide-black/6 overflow-hidden">
      {#each items as it (it.id)}
        <div class="px-5 py-3.5 flex items-center justify-between gap-4 hover:bg-white/35 transition-colors">
          <div class="flex items-center gap-3 min-w-0">
            <input type="checkbox" bind:checked={selected[it.id]} class="h-4 w-4 shrink-0" />
            <div class="min-w-0">
              <div class="flex items-center gap-2">
                <span class="text-sm font-medium text-[#181A1E] truncate">{it.file_name}</span>
                <span class="neu-raised rounded px-1.5 py-0.5 text-[10px] uppercase text-[#5B616B]">{it.category}</span>
              </div>
              <p class="text-xs font-mono text-[#5B616B] truncate mt-0.5">Original: {it.original_path}</p>
            </div>
          </div>
          <div class="text-right shrink-0">
            <div class="text-xs font-semibold tabular-nums text-[#181A1E]">{formatBytes(it.size)}</div>
            <div class="text-[11px] text-[#8A919C]">{new Date(it.quarantined_at).toLocaleDateString()}</div>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
