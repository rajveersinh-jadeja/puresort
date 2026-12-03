<script lang="ts">
  import { History, RotateCcw, RefreshCw } from "lucide-svelte";
  import { onMount } from "svelte";
  import { formatBytes, getHistory, undoBatch } from "../api";
  import type { MoveBatchSummary } from "../types";

  let batches = $state<MoveBatchSummary[]>([]);
  let loading = $state(false);
  let undoingId = $state<string | null>(null);
  let message = $state("");
  let errorMsg = $state("");

  async function refresh() {
    loading = true;
    errorMsg = "";
    try {
      const res = await getHistory();
      batches = res.batches ?? [];
    } catch (e) {
      errorMsg = String(e);
    } finally {
      loading = false;
    }
  }

  onMount(refresh);

  async function handleUndo(batchId: string) {
    undoingId = batchId;
    message = "";
    errorMsg = "";
    try {
      const res = await undoBatch(batchId);
      message = `Restored ${res.restored_count} file(s) to their original locations.`;
      if (res.failed_count > 0 && res.errors?.length) {
        errorMsg = `${res.failed_count} file(s) failed: ${res.errors[0]}`;
      }
      await refresh();
    } catch (e) {
      errorMsg = String(e);
    } finally {
      undoingId = null;
    }
  }
</script>

<div class="space-y-5">
  <div class="flex items-center justify-between px-1">
    <div>
      <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Move History &amp; Undo</h1>
      <p class="mt-1 text-sm text-[#5B616B]">
        Every organization batch is logged locally so you can restore files back to their original paths.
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

  {#if batches.length === 0}
    <div class="glass-panel rounded-2xl p-12 text-center">
      <div class="mx-auto mb-3 h-11 w-11 rounded-2xl neu-raised flex items-center justify-center text-[#181A1E]">
        <History class="h-5 w-5" />
      </div>
      <p class="text-sm font-medium text-[#181A1E]">No Organization Batches Yet</p>
      <p class="text-xs text-[#5B616B] mt-1">Completed file organization runs will appear here with 1-click Undo.</p>
    </div>
  {:else}
    <div class="space-y-3">
      {#each batches as b (b.batch_id)}
        <div class="glass-panel rounded-2xl p-5 flex flex-wrap items-center justify-between gap-4">
          <div class="space-y-1 min-w-0">
            <div class="flex items-center gap-2">
              <span class="font-mono text-xs font-semibold text-[#181A1E]">{b.batch_id}</span>
              {#if b.undone}
                <span class="neu-inset rounded-md px-2 py-0.5 text-[10px] text-[#5B616B]">Restored</span>
              {:else}
                <span class="rounded-md bg-[#1C1E22] px-2 py-0.5 text-[10px] text-white">Active</span>
              {/if}
            </div>
            <p class="text-xs font-mono text-[#5B616B] truncate">Destination: {b.destination_dir}</p>
            <p class="text-[11px] text-[#8A919C] tabular-nums">
              {b.moved_count} files • {formatBytes(b.total_bytes)} • {new Date(b.created_at).toLocaleString()}
            </p>
          </div>

          <button
            type="button"
            onclick={() => handleUndo(b.batch_id)}
            disabled={b.undone || undoingId === b.batch_id}
            class="btn-glass inline-flex items-center gap-1.5 rounded-xl px-4 py-2 text-xs font-medium disabled:opacity-35"
          >
            <RotateCcw class="h-3.5 w-3.5" />
            {undoingId === b.batch_id ? "Restoring..." : "Undo Move Batch"}
          </button>
        </div>
      {/each}
    </div>
  {/if}
</div>
