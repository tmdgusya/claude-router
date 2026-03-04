package control

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/storage"
)

type API struct {
	cfg        *config.Config
	store      storage.Store
	configPath string
}

func NewAPI(cfg *config.Config, store storage.Store, configPath string) *API {
	return &API{cfg: cfg, store: store, configPath: configPath}
}

func (a *API) HandleStatus(w http.ResponseWriter, r *http.Request) {
	stats, err := a.store.LegacySummary()
	if err != nil {
		log.Printf("[api] LegacySummary error: %v", err)
		stats = make(map[string]*storage.LegacyProviderStats)
	}
	status := map[string]interface{}{
		"current_task": a.cfg.GetCurrentTask(),
		"stats":        stats,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

func (a *API) HandleSetTaskType(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TaskType string `json:"task_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	if err := a.cfg.SetCurrentTask(req.TaskType); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "current_task": req.TaskType})
}

func (a *API) HandleReload(w http.ResponseWriter, r *http.Request) {
	if a.configPath == "" {
		http.Error(w, `{"error":"no config path"}`, http.StatusInternalServerError)
		return
	}
	newCfg, err := config.Load(a.configPath)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	// Preserve current task from old config if not set
	*a.cfg = *newCfg
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "reloaded"})
}

func (a *API) HandleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := a.store.LegacySummary()
	if err != nil {
		log.Printf("[api] LegacySummary error: %v", err)
		stats = make(map[string]*storage.LegacyProviderStats)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (a *API) HandleStatsReset(w http.ResponseWriter, r *http.Request) {
	// SQLite storage does not support reset — historical records are preserved.
	// Return success for backward compatibility but do not truncate data.
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"message": "stats reset is a no-op with SQLite storage; historical records are preserved",
	})
}

func (a *API) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func (a *API) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/status", a.HandleStatus)
	mux.HandleFunc("PUT /api/task-type", a.HandleSetTaskType)
	mux.HandleFunc("POST /api/reload", a.HandleReload)
	mux.HandleFunc("GET /api/stats", a.HandleStats)
	mux.HandleFunc("POST /api/stats/reset", a.HandleStatsReset)
	mux.HandleFunc("GET /api/health", a.HandleHealth)
}
