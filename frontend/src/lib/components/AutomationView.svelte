<script lang="ts">
  import { onMount } from "svelte";
  import { Clock, Plus, Play, Trash2, FolderOpen } from "lucide-svelte";
  import { automationDelete, automationList, automationRunNow, automationSave, pickFolders } from "../api";
  import type { AutomationRule } from "../types";

  let rules = $state<AutomationRule[]>([]);
  let name = $state("");
  let watchPath = $state("");
  let destinationDir = $state("");
  let intervalMinutes = $state(60);
  let action = $state<"notify" | "quarantine_exact" | "organize">("notify");
  let saving = $state(false);
  let notice = $state("");

  async function refresh() {
    try {
      const res = await automationList();
      rules = res.rules ?? [];
    } catch (e) {
      notice = String(e);
    }
  }

  onMount(refresh);

  async function browseWatch() {
    const picked = await pickFolders(false);
    if (picked.length > 0) watchPath = picked[0];
  }

  async function browseDest() {
    const picked = await pickFolders(false);
    if (picked.length > 0) destinationDir = picked[0];
  }

  async function createRule() {
    if (!name.trim() || !watchPath.trim()) return;
    saving = true;
    notice = "";
    try {
      await automationSave({
        name: name.trim(),
        watch_path: watchPath.trim(),
        interval_minutes: intervalMinutes,
        action,
        destination_dir: destinationDir.trim(),
        enabled: true,
      });
      name = "";
      watchPath = "";
      destinationDir = "";
      await refresh();
      notice = "Automation rule saved.";
    } catch (e) {
      notice = String(e);
    } finally {
      saving = false;
    }
  }

  async function toggleEnabled(r: AutomationRule) {
    await automationSave({ ...r, enabled: !r.enabled });
    await refresh();
  }

  async function runNow(id: string) {
    const updated = await automationRunNow(id);
    notice = updated.last_summary ?? "Rule executed.";
    await refresh();
  }

  async function removeRule(id: string) {
    await automationDelete(id);
    await refresh();
  }
</script>

<div class="space-y-6">
  <div class="px-1">
    <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Automation</h1>
    <p class="mt-1 text-sm text-[#5B616B]">
      Configure folder watchers and scheduled checks while PureSort is open.
    </p>
  </div>

  {#if notice}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E]">{notice}</div>
  {/if}

  <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <div class="glass-panel rounded-2xl p-6 space-y-4">
      <h2 class="text-sm font-semibold text-[#181A1E]">New Watch Rule</h2>

      <div>
        <label class="block text-xs text-[#5B616B] mb-1" for="rule-name">Rule name</label>
        <input
          id="rule-name"
          type="text"
          bind:value={name}
          placeholder="e.g. Downloads Cleanup"
          class="w-full neu-inset rounded-xl px-3 py-2 text-xs text-[#181A1E] focus:outline-none"
        />
      </div>

      <div>
        <label class="block text-xs text-[#5B616B] mb-1" for="watch-path">Watch folder</label>
        <div class="flex gap-2">
          <input
            id="watch-path"
            type="text"
            readonly
            value={watchPath}
            placeholder="Pick folder..."
            class="flex-1 neu-inset rounded-xl px-3 py-2 text-xs font-mono text-[#181A1E] focus:outline-none"
          />
          <button type="button" onclick={browseWatch} class="btn-glass rounded-xl px-3 py-2 text-xs">
            <FolderOpen class="h-4 w-4" />
          </button>
        </div>
      </div>

      <div>
        <label class="block text-xs text-[#5B616B] mb-1" for="rule-action">Action</label>
        <select id="rule-action" bind:value={action} class="w-full neu-inset rounded-xl px-3 py-2 text-xs text-[#181A1E] focus:outline-none">
          <option value="notify">Monitor &amp; report folder stats</option>
          <option value="quarantine_exact">Auto-quarantine exact duplicates</option>
          <option value="organize">Auto-organize into destination</option>
        </select>
      </div>

      {#if action === "organize"}
        <div>
          <label class="block text-xs text-[#5B616B] mb-1" for="dest-path">Destination folder</label>
          <div class="flex gap-2">
            <input
              id="dest-path"
              type="text"
              readonly
              value={destinationDir}
              placeholder="Pick destination..."
              class="flex-1 neu-inset rounded-xl px-3 py-2 text-xs font-mono text-[#181A1E] focus:outline-none"
            />
            <button type="button" onclick={browseDest} class="btn-glass rounded-xl px-3 py-2 text-xs">
              <FolderOpen class="h-4 w-4" />
            </button>
          </div>
        </div>
      {/if}

      <div>
        <label class="block text-xs text-[#5B616B] mb-1" for="rule-interval">Check interval (minutes)</label>
        <input
          id="rule-interval"
          type="number"
          min="5"
          max="1440"
          bind:value={intervalMinutes}
          class="w-full neu-inset rounded-xl px-3 py-2 text-xs text-[#181A1E] focus:outline-none"
        />
      </div>

      <button
        type="button"
        onclick={createRule}
        disabled={!name.trim() || !watchPath.trim() || saving}
        class="btn-primary w-full inline-flex items-center justify-center gap-2 rounded-xl px-4 py-2.5 text-xs font-semibold disabled:opacity-40"
      >
        <Plus class="h-3.5 w-3.5" />
        {saving ? "Saving..." : "Add Automation Rule"}
      </button>
    </div>

    <div class="lg:col-span-2 glass-panel rounded-2xl p-6 space-y-3">
      <h2 class="text-sm font-semibold text-[#181A1E]">Configured Rules</h2>
      {#if rules.length === 0}
        <div class="neu-inset rounded-xl p-10 text-center">
          <Clock class="h-8 w-8 mx-auto mb-2 text-[#5B616B]" />
          <p class="text-xs text-[#5B616B]">No automation rules yet. Create one on the left.</p>
        </div>
      {:else}
        <div class="space-y-3">
          {#each rules as r (r.id)}
            <div class="neu-inset rounded-xl p-4 flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0 space-y-1">
                <div class="flex items-center gap-2">
                  <span class="text-sm font-semibold text-[#181A1E]">{r.name}</span>
                  <span class="neu-raised rounded px-2 py-0.5 text-[10px] text-[#5B616B]">{r.action}</span>
                  <span class="text-[11px] text-[#8A919C] tabular-nums">Every {r.interval_minutes}m</span>
                </div>
                <p class="text-xs font-mono text-[#5B616B] truncate">{r.watch_path}</p>
                {#if r.last_summary}
                  <p class="text-[11px] text-[#5B616B]">{r.last_summary}</p>
                {/if}
              </div>

              <div class="flex items-center gap-2 shrink-0">
                <button type="button" onclick={() => toggleEnabled(r)} class="btn-glass rounded-lg px-3 py-1.5 text-xs">
                  {r.enabled ? "Enabled" : "Paused"}
                </button>
                <button type="button" onclick={() => runNow(r.id)} class="btn-glass rounded-lg p-1.5" title="Run now">
                  <Play class="h-3.5 w-3.5" />
                </button>
                <button type="button" onclick={() => removeRule(r.id)} class="btn-glass rounded-lg p-1.5" title="Delete rule">
                  <Trash2 class="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>
</div>
