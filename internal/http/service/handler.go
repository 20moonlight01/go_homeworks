package service

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	api "github.com/20moonlight01/go_homeworks/internal/generated"
	"github.com/20moonlight01/go_homeworks/internal/http/ctxlog"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Handler struct {
	pinger  Pinger
	timeout time.Duration
}

func NewHandler(p Pinger, timeout time.Duration) *Handler {
	return &Handler{pinger: p, timeout: timeout}
}

func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: api.Ok})
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	checkCtx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	w.Header().Set("Content-Type", "application/json")

	if err := h.pinger.Ping(checkCtx); err != nil {
		if entry := ctxlog.FromContext(r.Context()); entry != nil {
			entry.Err = err
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: api.Unavailable})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: api.Ok})
}
