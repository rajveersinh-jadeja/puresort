package vault

import (
	"testing"

	"github.com/vaultclean/engine/internal/types"
)

func TestVaultDPAPIRoundTripAndUpdates(t *testing.T) {
	dir := t.TempDir()
	v, err := Open(dir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}

	gemini := types.ProviderGemini
	grok := types.ProviderGrok
	nim := types.ProviderNvidiaNIM
	key1 := "AIzaSyTestGeminiKey12345"
	key2 := "AIzaSyUpdatedGeminiKey9999"
	grokKey := "xai-test-grok-secret-777"
	nimKey := "nvapi-test-nvidia-secret-888"
	done := true

	// 1. Save Gemini key on first setup
	settings, err := v.Update(types.SaveSettingsRequest{
		Provider:       &gemini,
		APIKey:         &key1,
		FirstSetupDone: &done,
	})
	if err != nil {
		t.Fatalf("save gemini key: %v", err)
	}
	if !settings.FirstSetupDone || !settings.Providers[gemini].HasKey {
		t.Fatalf("expected gemini key to be stored and setup marked done")
	}

	// 2. Update Gemini key & add Grok + NVIDIA NIM keys
	if _, err := v.Update(types.SaveSettingsRequest{Provider: &gemini, APIKey: &key2}); err != nil {
		t.Fatalf("update gemini key: %v", err)
	}
	if _, err := v.Update(types.SaveSettingsRequest{Provider: &grok, APIKey: &grokKey}); err != nil {
		t.Fatalf("save grok key: %v", err)
	}
	if _, err := v.Update(types.SaveSettingsRequest{Provider: &nim, APIKey: &nimKey}); err != nil {
		t.Fatalf("save nvidia nim key: %v", err)
	}

	// 3. Re-open vault from disk to verify persistence across restarts
	v2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen vault: %v", err)
	}

	gotGem, _, _, ok := v2.GetDecryptedProvider(gemini)
	if !ok || gotGem != key2 {
		t.Fatalf("expected updated gemini key %q, got %q (ok=%v)", key2, gotGem, ok)
	}
	gotGrok, _, _, ok := v2.GetDecryptedProvider(grok)
	if !ok || gotGrok != grokKey {
		t.Fatalf("expected grok key %q, got %q (ok=%v)", grokKey, gotGrok, ok)
	}
	gotNim, _, _, ok := v2.GetDecryptedProvider(nim)
	if !ok || gotNim != nimKey {
		t.Fatalf("expected nvidia nim key %q, got %q (ok=%v)", nimKey, gotNim, ok)
	}
}
