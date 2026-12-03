<script lang="ts">
  import { untrack } from "svelte";
  import { KeyRound, Sparkles, Lock, CheckCircle2, AlertCircle } from "lucide-svelte";
  import { saveSettings, testAIConnection } from "../api";
  import type { AIProvider, AppSettings, OrganizeRules } from "../types";

  let {
    settings,
    onSaved,
  }: {
    settings: AppSettings;
    onSaved: (updated: AppSettings) => void;
  } = $props();

  const initProvider = untrack(() => settings.active_provider || "gemini");
  let selectedProvider = $state<AIProvider>(initProvider);
  let apiKeyInput = $state("");
  let modelInput = $state(untrack(() => settings.providers?.[initProvider]?.model ?? ""));
  let baseUrlInput = $state(untrack(() => settings.providers?.[initProvider]?.base_url ?? ""));
  let rules = $state<OrganizeRules>(untrack(() => ({ ...settings.rules })));

  let saving = $state(false);
  let testing = $state(false);
  let statusMsg = $state("");
  let errorMsg = $state("");

  const providerMeta: Record<AIProvider, { name: string; placeholder: string }> = {
    gemini: { name: "Google Gemini", placeholder: "AIzaSy..." },
    grok: { name: "xAI Grok", placeholder: "xai-..." },
    nvidia_nim: { name: "NVIDIA NIM", placeholder: "nvapi-..." },
  };

  function selectProvider(p: AIProvider) {
    selectedProvider = p;
    const info = settings.providers?.[p];
    modelInput = info?.model ?? "";
    baseUrlInput = info?.base_url ?? "";
    apiKeyInput = "";
    statusMsg = "";
    errorMsg = "";
  }

  async function saveAll() {
    saving = true;
    statusMsg = "";
    errorMsg = "";
    try {
      const payload: Record<string, unknown> = {
        active_provider: selectedProvider,
        provider: selectedProvider,
        first_setup_done: true,
        rules,
      };
      if (apiKeyInput.trim()) payload.api_key = apiKeyInput.trim();
      if (modelInput.trim()) payload.model = modelInput.trim();
      if (baseUrlInput.trim()) payload.base_url = baseUrlInput.trim();

      const updated = await saveSettings(payload);
      apiKeyInput = "";
      statusMsg = "Settings and encrypted API key saved.";
      onSaved(updated);
    } catch (e) {
      errorMsg = String(e);
    } finally {
      saving = false;
    }
  }

  async function testAI() {
    testing = true;
    statusMsg = "";
    errorMsg = "";
    try {
      const res = await testAIConnection(selectedProvider, apiKeyInput.trim(), modelInput.trim(), baseUrlInput.trim());
      statusMsg = res.ok ? "Connection verified." : "Test failed.";
    } catch (e) {
      errorMsg = String(e);
    } finally {
      testing = false;
    }
  }

  const currentStatus = $derived(settings.providers?.[selectedProvider]);
</script>

<div class="space-y-6">
  <div class="px-1">
    <h1 class="text-2xl font-semibold tracking-tight text-[#181A1E]">Settings</h1>
    <p class="mt-1 text-sm text-[#5B616B]">
      Manage AI API keys, default song sorting rules, and deletion preferences.
    </p>
  </div>

  {#if statusMsg}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E] flex items-center gap-2">
      <CheckCircle2 class="h-4 w-4 shrink-0" />
      <span>{statusMsg}</span>
    </div>
  {/if}
  {#if errorMsg}
    <div class="glass-card rounded-2xl px-4 py-3 text-xs text-[#181A1E] flex items-center gap-2 border border-[#181A1E]/25">
      <AlertCircle class="h-4 w-4 shrink-0" />
      <span>{errorMsg}</span>
    </div>
  {/if}

  <div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
    <div class="glass-panel rounded-2xl p-6 space-y-4">
      <div class="flex items-center gap-2">
        <KeyRound class="h-4 w-4 text-[#5B616B]" />
        <h2 class="text-sm font-semibold text-[#181A1E]">AI Provider &amp; DPAPI Key Vault</h2>
      </div>

      <div class="grid grid-cols-3 gap-2">
        {#each (["gemini", "grok", "nvidia_nim"] as AIProvider[]) as p}
          <button
            type="button"
            onclick={() => selectProvider(p)}
            class="rounded-xl p-2.5 text-xs font-medium transition-colors {selectedProvider === p
              ? 'bg-[#1C1E22] text-white'
              : 'neu-raised text-[#181A1E]'}"
          >
            {providerMeta[p].name}
          </button>
        {/each}
      </div>

      <div class="neu-inset rounded-xl p-4 space-y-3">
        <div class="flex items-center justify-between text-xs">
          <span class="font-medium text-[#181A1E]">{providerMeta[selectedProvider].name}</span>
          {#if currentStatus?.has_key}
            <span class="inline-flex items-center gap-1 text-[#5B616B]">
              <Lock class="h-3 w-3" />
              Saved: <code class="bg-white/70 px-1.5 py-0.5 rounded text-[#181A1E]">{currentStatus.masked_key}</code>
            </span>
          {:else}
            <span class="text-[#8A919C]">No key saved</span>
          {/if}
        </div>

        <input
          type="password"
          bind:value={apiKeyInput}
          placeholder={currentStatus?.has_key ? "Enter new key to update..." : providerMeta[selectedProvider].placeholder}
          class="w-full rounded-lg bg-white/80 border border-black/10 px-3 py-2 text-xs text-[#181A1E] focus:outline-none"
        />

        <div class="grid grid-cols-2 gap-2.5">
          <input type="text" bind:value={modelInput} placeholder="Model" class="rounded-lg bg-white/80 border border-black/10 px-3 py-2 text-xs text-[#181A1E]" />
          <input type="text" bind:value={baseUrlInput} placeholder="Base URL" class="rounded-lg bg-white/80 border border-black/10 px-3 py-2 text-xs text-[#181A1E]" />
        </div>
      </div>

      <button
        type="button"
        onclick={testAI}
        disabled={testing || (!apiKeyInput.trim() && !currentStatus?.has_key)}
        class="btn-glass inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-medium disabled:opacity-40"
      >
        <Sparkles class="h-3.5 w-3.5" />
        {testing ? "Testing..." : "Test Connection"}
      </button>
    </div>

    <div class="glass-panel rounded-2xl p-6 space-y-4">
      <h2 class="text-sm font-semibold text-[#181A1E]">Default Rules &amp; Preferences</h2>

      <div>
        <div class="flex justify-between text-xs mb-1">
          <span class="text-[#5B616B]">Default Old Gen / New Gen cutoff year</span>
          <span class="font-mono font-semibold text-[#181A1E] tabular-nums">{rules.old_gen_cutoff_year}</span>
        </div>
        <input type="range" min="1980" max="2024" bind:value={rules.old_gen_cutoff_year} class="w-full" />
      </div>

      <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
        <input type="checkbox" bind:checked={rules.rename_songs_cleanly} />
        Cleanly rename organized songs (Artist - Title (Year).ext)
      </label>

      <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
        <input type="checkbox" bind:checked={rules.cleanup_empty_folders} />
        Remove empty source folders after organizing
      </label>

      <label class="flex items-center gap-2 text-xs text-[#181A1E] cursor-pointer">
        <input type="checkbox" bind:checked={rules.use_ai_classification} />
        Use AI enrichment for untagged songs and documents
      </label>

      <div>
        <label class="block text-xs text-[#5B616B] mb-1" for="default-del">Default Duplicate Removal Mode</label>
        <select id="default-del" bind:value={rules.default_delete_mode} class="w-full neu-inset rounded-xl px-3 py-2 text-xs text-[#181A1E] focus:outline-none">
          <option value="quarantine">Move to Quarantine Vault (Safest)</option>
          <option value="recycle_bin">Move to Windows Recycle Bin</option>
          <option value="permanent">Permanent Delete</option>
        </select>
      </div>

      <div class="pt-2">
        <button type="button" onclick={saveAll} disabled={saving} class="btn-primary rounded-xl px-5 py-2.5 text-xs font-semibold disabled:opacity-40">
          {saving ? "Saving..." : "Save All Settings"}
        </button>
      </div>
    </div>
  </div>
</div>
