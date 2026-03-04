package control

import (
	"encoding/json"
	"net/http"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/logging"
)

type API struct {
	cfg        *config.Config
	stats      *logging.TokenStats
	configPath string
}

func NewAPI(cfg *config.Config, stats *logging.TokenStats, configPath string) *API {
	return &API{cfg: cfg, stats: stats, configPath: configPath}
}

func (a *API) HandleStatus(w http.ResponseWriter, r *http.Request) {
	status := map[string]interface{}{
		"current_task": a.cfg.GetCurrentTask(),
		"stats":        a.stats.Summary(),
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(a.stats.Summary())
}

func (a *API) HandleStatsReset(w http.ResponseWriter, r *http.Request) {
	a.stats.Reset()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "reset"})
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
