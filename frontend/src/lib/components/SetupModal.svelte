<script lang="ts">
  import { untrack } from "svelte";
  import { KeyRound, CheckCircle2, AlertCircle, Sparkles, Lock, X } from "lucide-svelte";
  import { saveSettings, testAIConnection } from "../api";
  import type { AIProvider, AppSettings } from "../types";

  let {
    settings,
    isFirstSetup = false,
    onClose,
    onSaved,
  }: {
    settings: AppSettings;
    isFirstSetup?: boolean;
    onClose: () => void;
    onSaved: (updated: AppSettings) => void;
  } = $props();

  const initProvider = untrack(() => settings.active_provider || "gemini");
  let selectedProvider = $state<AIProvider>(initProvider);
  let apiKeyInput = $state("");
  let modelInput = $state(untrack(() => settings.providers?.[initProvider]?.model ?? ""));
  let baseUrlInput = $state(untrack(() => settings.providers?.[initProvider]?.base_url ?? ""));
  let saving = $state(false);
  let testing = $state(false);
  let statusMsg = $state("");
  let errorMsg = $state("");

  const providerMeta: Record<AIProvider, { name: string; placeholder: string; hint: string }> = {
    gemini: {
      name: "Google Gemini",
      placeholder: "AIzaSy...",
      hint: "Identifies song era and document topics when file tags are missing.",
    },
    grok: {
      name: "xAI Grok",
      placeholder: "xai-...",
      hint: "Uses api.x.ai/v1 for missing media metadata enrichment.",
    },
    nvidia_nim: {
      name: "NVIDIA NIM",
      placeholder: "nvapi-...",
      hint: "Uses integrate.api.nvidia.com/v1 hosted models.",
    },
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

  async function handleSave(skipKey = false) {
    saving = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const payload: Record<string, unknown> = {
        active_provider: selectedProvider,
        provider: selectedProvider,
        first_setup_done: true,
      };
      if (!skipKey && apiKeyInput.trim().length > 0) {
        payload.api_key = apiKeyInput.trim();
      }
      if (modelInput.trim().length > 0) {
        payload.model = modelInput.trim();
      }
      if (baseUrlInput.trim().length > 0) {
        payload.base_url = baseUrlInput.trim();
      }
      const updated = await saveSettings(payload);
      apiKeyInput = "";
      statusMsg = "Saved and encrypted locally with Windows DPAPI.";
      onSaved(updated);
      if (isFirstSetup) {
        onClose();
      }
    } catch (e) {
      errorMsg = String(e);
    } finally {
      saving = false;
    }
  }

  async function handleTest() {
    testing = true;
    errorMsg = "";
    statusMsg = "";
    try {
      const res = await testAIConnection(
        selectedProvider,
        apiKeyInput.trim(),
        modelInput.trim(),
        baseUrlInput.trim()
      );
      statusMsg = res.ok ? "Connection verified." : "Connection test failed.";
    } catch (e) {
      errorMsg = String(e);
    } finally {
      testing = false;
    }
  }

  const currentStatus = $derived(settings.providers?.[selectedProvider]);
</script>

<div class="fixed inset-0 z-50 flex items-center justify-center bg-[#181A1E]/35 backdrop-blur-sm p-4">
  <div class="w-full max-w-xl glass-panel rounded-2xl overflow-hidden">
    <div class="flex items-center justify-between border-b border-black/10 px-6 py-4">
      <div class="flex items-center gap-3">
        <div class="flex h-9 w-9 items-center justify-center rounded-xl neu-raised text-[#181A1E]">
          <KeyRound class="h-4 w-4" />
        </div>
        <div>
          <h2 class="text-base font-semibold text-[#181A1E]">
            {isFirstSetup ? "Configure AI Assistant (Optional)" : "AI Provider & API Keys"}
          </h2>
          <p class="text-xs text-[#5B616B]">
            Encrypted locally via Windows DPAPI and remembered across updates.
          </p>
        </div>
      </div>
      {#if !isFirstSetup}
        <button
          type="button"
          onclick={onClose}
          class="btn-glass rounded-lg p-1.5 text-[#5B616B] hover:text-[#181A1E]"
          aria-label="Close settings"
        >
          <X class="h-4 w-4" />
        </button>
      {/if}
    </div>

    <div class="p-6 space-y-5">
      <div class="grid grid-cols-3 gap-3">
        {#each (["gemini", "grok", "nvidia_nim"] as AIProvider[]) as p}
          {@const meta = providerMeta[p]}
          {@const saved = settings.providers?.[p]}
          <button
            type="button"
            onclick={() => selectProvider(p)}
            class="text-left rounded-xl p-3.5 transition-colors {selectedProvider === p
              ? 'bg-[#1C1E22] text-white shadow-md'
              : 'neu-raised text-[#181A1E]'}"
          >
            <div class="flex items-center justify-between gap-1.5">
              <span class="font-medium text-xs">{meta.name}</span>
              {#if saved?.has_key}
                <span class="rounded px-1.5 py-0.5 text-[10px] {selectedProvider === p ? 'bg-white/20 text-white' : 'bg-[#181A1E]/10 text-[#181A1E]'}">
                  Saved
                </span>
              {/if}
            </div>
            <p class="mt-1.5 text-[11px] leading-snug {selectedProvider === p ? 'text-white/75' : 'text-[#5B616B]'}">
              {meta.hint}
            </p>
          </button>
        {/each}
      </div>

      <div class="neu-inset rounded-xl p-4 space-y-3.5">
        <div class="flex items-center justify-between text-xs">
          <span class="text-[#181A1E] font-medium">{providerMeta[selectedProvider].name}</span>
          {#if currentStatus?.has_key}
            <span class="inline-flex items-center gap-1.5 text-[#5B616B]">
              <Lock class="h-3 w-3 text-[#181A1E]" />
              Saved: <code class="bg-white/70 px-1.5 py-0.5 rounded text-[#181A1E]">{currentStatus.masked_key}</code>
            </span>
          {:else}
            <span class="text-[#8A919C]">Not configured</span>
          {/if}
        </div>

        <div>
          <label class="block text-xs font-medium text-[#5B616B] mb-1.5" for="api-key-input">
            {currentStatus?.has_key ? "Update API key (leave blank to keep saved key)" : "API key"}
          </label>
          <input
            id="api-key-input"
            type="password"
            bind:value={apiKeyInput}
            placeholder={currentStatus?.has_key ? "Enter new key to replace saved key" : providerMeta[selectedProvider].placeholder}
            class="w-full rounded-lg bg-white/80 border border-black/10 px-3 py-2 text-xs text-[#181A1E] placeholder:text-[#8A919C] focus:border-[#181A1E] focus:outline-none"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-xs font-medium text-[#5B616B] mb-1.5" for="model-input">Model</label>
            <input
              id="model-input"
              type="text"
              bind:value={modelInput}
              class="w-full rounded-lg bg-white/80 border border-black/10 px-3 py-2 text-xs text-[#181A1E] focus:border-[#181A1E] focus:outline-none"
            />
          </div>
          <div>
            <label class="block text-xs font-medium text-[#5B616B] mb-1.5" for="baseurl-input">Endpoint URL</label>
            <input
              id="baseurl-input"
              type="text"
              bind:value={baseUrlInput}
              class="w-full rounded-lg bg-white/80 border border-black/10 px-3 py-2 text-xs text-[#181A1E] focus:border-[#181A1E] focus:outline-none"
            />
          </div>
        </div>
      </div>

      {#if statusMsg}
        <div class="flex items-center gap-2 glass-card rounded-xl px-3.5 py-2.5 text-xs text-[#181A1E]">
          <CheckCircle2 class="h-4 w-4 shrink-0" />
          <span>{statusMsg}</span>
        </div>
      {/if}
      {#if errorMsg}
        <div class="flex items-center gap-2 rounded-xl border border-[#181A1E]/30 bg-white/70 px-3.5 py-2.5 text-xs text-[#181A1E]">
          <AlertCircle class="h-4 w-4 shrink-0" />
          <span class="break-all">{errorMsg}</span>
        </div>
      {/if}

      <div class="flex items-center justify-between pt-1">
        <button
          type="button"
          onclick={handleTest}
          disabled={testing || (!apiKeyInput.trim() && !currentStatus?.has_key)}
          class="btn-glass inline-flex items-center gap-2 rounded-xl px-4 py-2 text-xs font-medium disabled:opacity-40"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {testing ? "Testing..." : "Test Connection"}
        </button>

        <div class="flex items-center gap-2">
          {#if isFirstSetup}
            <button
              type="button"
              onclick={() => handleSave(true)}
              disabled={saving}
              class="btn-glass rounded-xl px-4 py-2 text-xs font-medium"
            >
              Use Offline Mode
            </button>
          {/if}
          <button
            type="button"
            onclick={() => handleSave(false)}
            disabled={saving}
            class="btn-primary rounded-xl px-5 py-2 text-xs font-semibold disabled:opacity-50"
          >
            {saving ? "Saving..." : "Save Key"}
          </button>
        </div>
      </div>
    </div>
  </div>
</div>
