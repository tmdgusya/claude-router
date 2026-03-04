package control

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/roach/claude-router/internal/storage"
)

// DashboardAPI provides dashboard endpoints for token usage visualization.
type DashboardAPI struct {
	store storage.Store
}

// NewDashboardAPI creates a new DashboardAPI with the given store.
func NewDashboardAPI(store storage.Store) *DashboardAPI {
	return &DashboardAPI{store: store}
}

// HandleSummary returns aggregated token usage statistics.
// GET /api/dashboard/summary
func (d *DashboardAPI) HandleSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := d.store.Summary()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summary)
}

// HandleTimeSeries returns time-bucketed token usage data.
// GET /api/dashboard/timeseries?range=1h|24h|7d
func (d *DashboardAPI) HandleTimeSeries(w http.ResponseWriter, r *http.Request) {
	rangeStr := r.URL.Query().Get("range")
	if rangeStr == "" {
		rangeStr = "1h"
	}

	switch rangeStr {
	case "1h", "24h", "7d":
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "invalid range: must be 1h, 24h, or 7d",
		})
		return
	}

	points, err := d.store.TimeSeries(rangeStr)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"range":  rangeStr,
		"points": points,
	})
}

// HandleRequests returns recent request records.
// GET /api/dashboard/requests?limit=50
func (d *DashboardAPI) HandleRequests(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err != nil || parsed < 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "invalid limit: must be a positive integer",
			})
			return
		}
		limit = parsed
	}

	if limit > 500 {
		limit = 500
	}

	requests, err := d.store.RecentRequests(limit)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"requests": requests,
		"limit":    limit,
	})
}

// RegisterDashboardRoutes registers all dashboard API routes on the given mux.
func (d *DashboardAPI) RegisterDashboardRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/dashboard/summary", d.HandleSummary)
	mux.HandleFunc("GET /api/dashboard/timeseries", d.HandleTimeSeries)
	mux.HandleFunc("GET /api/dashboard/requests", d.HandleRequests)
}
