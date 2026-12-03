package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/vaultclean/engine/internal/ai"
	"github.com/vaultclean/engine/internal/automation"
	"github.com/vaultclean/engine/internal/organizer"
	"github.com/vaultclean/engine/internal/quarantine"
	"github.com/vaultclean/engine/internal/store"
	"github.com/vaultclean/engine/internal/types"
	"github.com/vaultclean/engine/internal/vault"
)

func defaultDataDir() string {
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "VaultClean")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".vaultclean")
}

func main() {
	port := flag.Int("port", 0, "TCP port to listen on (0 for ephemeral)")
	token := flag.String("token", "", "Bearer token required for HTTP requests")
	dataDir := flag.String("data-dir", defaultDataDir(), "Directory for vault.json and vaultclean.db")
	flag.Parse()

	v, err := vault.Open(*dataDir)
	if err != nil {
		log.Fatalf("open vault: %v", err)
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open sqlite store: %v", err)
	}
	defer st.Close()

	aiClient := ai.NewClient()
	planner := organizer.NewPlanner(v, st, aiClient)
	mover := organizer.NewMover(st)
	qMgr := quarantine.NewManager(st, *dataDir)
	sched := automation.NewScheduler(st)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, v.GetSettings())
	})
	mux.HandleFunc("PUT /settings", func(w http.ResponseWriter, r *http.Request) {
		var req types.SaveSettingsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		updated, err := v.Update(req)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	mux.HandleFunc("POST /settings/test-ai", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Provider types.AIProvider `json:"provider"`
			APIKey   string           `json:"api_key"`
			Model    string           `json:"model"`
			BaseURL  string           `json:"base_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		apiKey := strings.TrimSpace(req.APIKey)
		model := strings.TrimSpace(req.Model)
		baseURL := strings.TrimSpace(req.BaseURL)
		if apiKey == "" {
			savedKey, savedModel, savedURL, ok := v.GetDecryptedProvider(req.Provider)
			if !ok {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("no API key provided or saved for %s", req.Provider))
				return
			}
			apiKey = savedKey
			if model == "" {
				model = savedModel
			}
			if baseURL == "" {
				baseURL = savedURL
			}
		}
		reply, err := aiClient.TestConnection(r.Context(), req.Provider, apiKey, model, baseURL)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reply": reply})
	})
	mux.HandleFunc("POST /duplicates/rank", func(w http.ResponseWriter, r *http.Request) {
		var req types.RankDuplicatesRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		rules := v.GetSettings().Rules
		if req.Rules != nil {
			rules = *req.Rules
		}
		ranked := organizer.RankDuplicates(req.Groups, rules)
		writeJSON(w, http.StatusOK, map[string]any{"groups": ranked})
	})
	mux.HandleFunc("POST /organize/plan", func(w http.ResponseWriter, r *http.Request) {
		var req types.OrganizePlanRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if strings.TrimSpace(req.DestinationDir) == "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("destination_dir is required"))
			return
		}
		plan, err := planner.BuildPlan(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("POST /organize/execute", func(w http.ResponseWriter, r *http.Request) {
		var req types.ExecuteMoveRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res, err := mover.Execute(req)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /history", func(w http.ResponseWriter, r *http.Request) {
		batches, err := st.ListBatches()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if batches == nil {
			batches = []types.MoveBatchSummary{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"batches": batches})
	})
	mux.HandleFunc("POST /history/undo/{batchId}", func(w http.ResponseWriter, r *http.Request) {
		batchID := r.PathValue("batchId")
		res, err := mover.UndoBatch(batchID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /overview", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, st.GetOverviewStats())
	})
	mux.HandleFunc("GET /quarantine", func(w http.ResponseWriter, r *http.Request) {
		items, err := qMgr.List()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	mux.HandleFunc("POST /quarantine/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Items []types.QuarantineInput `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		qDir := v.GetSettings().Rules.QuarantineDir
		res, err := qMgr.Add(qDir, req.Items)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /quarantine/restore", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, qMgr.Restore(req.IDs))
	})
	mux.HandleFunc("POST /quarantine/purge", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, qMgr.Purge(req.IDs))
	})
	mux.HandleFunc("GET /automation", func(w http.ResponseWriter, r *http.Request) {
		rules, err := sched.List()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
	})
	mux.HandleFunc("POST /automation", func(w http.ResponseWriter, r *http.Request) {
		var rule types.AutomationRule
		if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		saved, err := sched.Save(rule)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, saved)
	})
	mux.HandleFunc("DELETE /automation/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := sched.Delete(id); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /automation/run/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		res, err := sched.RunRule(id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	handler := authMiddleware(*token, mux)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Signal readiness to the Rust Tauri parent process.
	fmt.Printf("READY {\"port\":%d}\n", actualPort)
	_ = os.Stdout.Sync()

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func authMiddleware(expectedToken string, next http.Handler) http.Handler {
	if expectedToken == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(expectedToken)) != 1 {
			writeErr(w, http.StatusUnauthorized, fmt.Errorf("unauthorized"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
