package middleware

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

func Metrics(meter metric.Meter) func(http.Handler) http.Handler {
	requestDuration, _ := meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of HTTP server requests"),
	)

	activeRequests, _ := meter.Int64UpDownCounter(
		"http.server.active_requests",
		metric.WithDescription("Number of active HTTP requests"),
	)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route := requestRoute(r)
			method := methodAttribute(r.Method)
			attrs := metric.WithAttributes(method, attribute.String("http.route", route))
			activeRequests.Add(r.Context(), 1, attrs)

			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: 0}

			defer func() {
				activeRequests.Add(r.Context(), -1, attrs)

				status := rec.status
				if p := recover(); p != nil {
					status = http.StatusInternalServerError
					defer panic(p)
				} else if status == 0 {
					status = http.StatusOK
				}

				requestDuration.Record(r.Context(), time.Since(start).Seconds(),
					metric.WithAttributes(method, attribute.String("http.route", route), attribute.Int("http.response.status_code", status)),
				)
			}()

			next.ServeHTTP(rec, r)
		})
	}
}

func requestRoute(r *http.Request) string {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil || rctx.Routes == nil {
		return UnknownRoute
	}

	path := rctx.RoutePath
	if path == "" {
		path = r.URL.RawPath
		if path == "" {
			path = r.URL.Path
		}
	}
	if path == "" {
		path = "/"
	}
	if route := rctx.Routes.Find(chi.NewRouteContext(), r.Method, path); route != "" {
		return route
	}
	return UnknownRoute
}

func methodAttribute(method string) attribute.KeyValue {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
	default:
		method = "_OTHER"
	}
	return attribute.String("http.request.method", method)
}
