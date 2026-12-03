package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vaultclean/engine/internal/types"
)

type persistedVault struct {
	FirstSetupDone bool                                       `json:"first_setup_done"`
	ActiveProvider types.AIProvider                           `json:"active_provider"`
	Secrets        map[types.AIProvider]types.ProviderSecret  `json:"secrets"`
	Rules          types.OrganizeRules                        `json:"rules"`
}

// Vault persists API keys (DPAPI-encrypted) and user rules to disk.
type Vault struct {
	mu   sync.RWMutex
	path string
	data persistedVault
}

func defaultModels() map[types.AIProvider]string {
	return map[types.AIProvider]string{
		types.ProviderGemini:    "gemini-2.5-flash",
		types.ProviderGrok:      "grok-3-mini",
		types.ProviderNvidiaNIM: "meta/llama-3.3-70b-instruct",
	}
}

func defaultBaseURLs() map[types.AIProvider]string {
	return map[types.AIProvider]string{
		types.ProviderGemini:    "https://generativelanguage.googleapis.com",
		types.ProviderGrok:      "https://api.x.ai/v1",
		types.ProviderNvidiaNIM: "https://integrate.api.nvidia.com/v1",
	}
}

// Open loads or initializes the vault file inside dataDir.
func Open(dataDir string) (*Vault, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	v := &Vault{
		path: filepath.Join(dataDir, "vault.json"),
		data: persistedVault{
			ActiveProvider: types.ProviderGemini,
			Secrets:        make(map[types.AIProvider]types.ProviderSecret),
			Rules:          types.DefaultOrganizeRules(),
		},
	}
	raw, err := os.ReadFile(v.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return v, v.saveLocked()
		}
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &v.data); err != nil {
			return nil, err
		}
	}
	if v.data.Secrets == nil {
		v.data.Secrets = make(map[types.AIProvider]types.ProviderSecret)
	}
	if v.data.ActiveProvider == "" {
		v.data.ActiveProvider = types.ProviderGemini
	}
	if v.data.Rules.OldGenCutoffYear == 0 {
		v.data.Rules = types.DefaultOrganizeRules()
	}
	return v, nil
}

func (v *Vault) saveLocked() error {
	raw, err := json.MarshalIndent(v.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := v.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, v.path)
}

func maskKey(plain string) string {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return ""
	}
	if len(plain) <= 6 {
		return "••••"
	}
	return plain[:3] + "••••" + plain[len(plain)-4:]
}

// GetSettings returns sanitized settings (keys masked, never raw).
func (v *Vault) GetSettings() types.AppSettings {
	v.mu.RLock()
	defer v.mu.RUnlock()

	models := defaultModels()
	urls := defaultBaseURLs()
	statuses := make(map[types.AIProvider]types.ProviderStatus)

	for _, p := range []types.AIProvider{types.ProviderGemini, types.ProviderGrok, types.ProviderNvidiaNIM} {
		sec, ok := v.data.Secrets[p]
		status := types.ProviderStatus{
			Provider: p,
			Model:    models[p],
			BaseURL:  urls[p],
		}
		if ok {
			if sec.Model != "" {
				status.Model = sec.Model
			}
			if sec.BaseURL != "" {
				status.BaseURL = sec.BaseURL
			}
			status.UpdatedAt = sec.UpdatedAt
			if sec.EncryptedKey != "" {
				if plain, err := decryptDPAPI(sec.EncryptedKey); err == nil && plain != "" {
					status.HasKey = true
					status.MaskedKey = maskKey(plain)
				}
			}
		}
		statuses[p] = status
	}

	return types.AppSettings{
		FirstSetupDone: v.data.FirstSetupDone,
		ActiveProvider: v.data.ActiveProvider,
		Providers:      statuses,
		Rules:          v.data.Rules,
	}
}

// Update saves a new or updated API key, provider selection, or rules.
func (v *Vault) Update(req types.SaveSettingsRequest) (types.AppSettings, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if req.ActiveProvider != nil && *req.ActiveProvider != "" {
		v.data.ActiveProvider = *req.ActiveProvider
	}
	if req.FirstSetupDone != nil {
		v.data.FirstSetupDone = *req.FirstSetupDone
	}
	if req.Rules != nil {
		rules := *req.Rules
		if rules.OldGenCutoffYear < 1900 || rules.OldGenCutoffYear > 2100 {
			rules.OldGenCutoffYear = 2010
		}
		if strings.TrimSpace(rules.OldGenLabel) == "" {
			rules.OldGenLabel = "Old Gen"
		}
		if strings.TrimSpace(rules.NewGenLabel) == "" {
			rules.NewGenLabel = "New Gen"
		}
		v.data.Rules = rules
	}

	if req.Provider != nil && *req.Provider != "" {
		p := *req.Provider
		sec := v.data.Secrets[p]
		sec.Provider = p
		if req.APIKey != nil {
			trimmed := strings.TrimSpace(*req.APIKey)
			if trimmed == "" {
				sec.EncryptedKey = ""
			} else {
				enc, err := encryptDPAPI(trimmed)
				if err != nil {
					return types.AppSettings{}, err
				}
				sec.EncryptedKey = enc
			}
			sec.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		}
		if req.Model != nil && strings.TrimSpace(*req.Model) != "" {
			sec.Model = strings.TrimSpace(*req.Model)
		}
		if req.BaseURL != nil {
			sec.BaseURL = strings.TrimSpace(*req.BaseURL)
		}
		v.data.Secrets[p] = sec
		if req.ActiveProvider == nil && req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
			v.data.ActiveProvider = p
		}
	}

	if err := v.saveLocked(); err != nil {
		return types.AppSettings{}, err
	}
	v.mu.Unlock()
	settings := v.GetSettings()
	v.mu.Lock()
	return settings, nil
}

// GetDecryptedProvider returns the plaintext API key, model, and base URL for a provider.
func (v *Vault) GetDecryptedProvider(p types.AIProvider) (apiKey string, model string, baseURL string, ok bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	if p == "" {
		p = v.data.ActiveProvider
	}
	models := defaultModels()
	urls := defaultBaseURLs()
	model = models[p]
	baseURL = urls[p]

	sec, exists := v.data.Secrets[p]
	if !exists || sec.EncryptedKey == "" {
		return "", model, baseURL, false
	}
	if sec.Model != "" {
		model = sec.Model
	}
	if sec.BaseURL != "" {
		baseURL = sec.BaseURL
	}
	plain, err := decryptDPAPI(sec.EncryptedKey)
	if err != nil || strings.TrimSpace(plain) == "" {
		return "", model, baseURL, false
	}
	return plain, model, baseURL, true
}
