package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/20moonlight01/go_homeworks/internal/http/domainerror"
)

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, holder := contextWithSpanHolder(r.Context())
			r = r.WithContext(ctx)

			bw := newBufferedResponseWriter()
			start := time.Now()

			defer func() {
				if p := recover(); p != nil {
					if p == http.ErrAbortHandler {
						panic(p)
					}

					logCtx := r.Context()
					if holder.span != nil {
						logCtx = trace.ContextWithSpan(logCtx, holder.span)
					}

					attrs := append(requestLogAttrs(r, http.StatusInternalServerError, start),
						"panic", p, "stack", string(debug.Stack()),
					)
					logger.ErrorContext(logCtx, "PANIC recovered", attrs...)
					domainerror.Write(w, r.WithContext(logCtx), fmt.Errorf("panic: %v", p))
				}
			}()

			next.ServeHTTP(bw, r)
			bw.flushTo(w)
		})
	}
}
