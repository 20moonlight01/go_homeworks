package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/20moonlight01/go_homeworks/internal/http/ctxlog"
)

func Logging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: 0}

			entry := &ctxlog.Entry{}
			r = r.WithContext(ctxlog.WithEntry(r.Context(), entry))

			next.ServeHTTP(rec, r)

			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			logFunc := logger.InfoContext
			if status >= 500 {
				logFunc = logger.ErrorContext
			}

			attrs := requestLogAttrs(r, status, start)
			if entry.Err != nil {
				attrs = append(attrs, "error", entry.Err.Error())
			}
			logFunc(r.Context(), "request handled", attrs...)
		})
	}
}

func requestLogAttrs(r *http.Request, status int, start time.Time) []any {
	return []any{
		"method", r.Method,
		"route", matchedRoute(r.Context()),
		"status", status,
		"duration_ms", time.Since(start).Milliseconds(),
	}
}
