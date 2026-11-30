package positions_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/gateway/push"
	"github.com/20moonlight01/go_homeworks/internal/model"
	pos "github.com/20moonlight01/go_homeworks/internal/worker/positions"
)

func TestWorker_PropagatesPushTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	oldTracer, oldPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	propagator := propagation.TraceContext{}
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagator)
	t.Cleanup(func() {
		otel.SetTracerProvider(oldTracer)
		otel.SetTextMapPropagator(oldPropagator)
	})

	received := make(chan trace.SpanContext, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := propagator.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		received <- trace.SpanContextFromContext(ctx)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	gateway := push.NewGateway(server.URL, 5*time.Second)
	defer gateway.Close()

	_, check := tp.Tracer("test").Start(t.Context(), "stale_check")
	check.End()
	trip := model.StaleTrip{Id: uuid.New(), DriverId: uuid.New(), CheckSpanContext: check.SpanContext()}
	pending := pos.NewPendingSet()
	pending.TryAdd(trip)
	queue := make(chan model.StaleTrip, 1)
	queue <- trip
	close(queue)

	metrics := NewMockworkerMetrics(gomock.NewController(t))
	metrics.EXPECT().IncPositionRequest(gomock.Any(), "success")
	metrics.EXPECT().RecordRequestDuration(gomock.Any(), gomock.Any(), "success")
	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, 1, 5*time.Second, slog.Default(), metrics, &wg)
	pool.Run(t.Context())
	wg.Wait()

	require.Len(t, received, 1)
	remote := <-received
	require.True(t, remote.IsValid(), "Push Service должен получить traceparent")

	var worker, httpClient sdktrace.ReadOnlySpan
	for _, span := range recorder.Ended() {
		switch {
		case span.Name() == "push.request":
			worker = span
		case span.SpanKind() == trace.SpanKindClient:
			httpClient = span
		}
	}
	require.NotNil(t, worker)
	require.NotNil(t, httpClient)
	require.False(t, worker.Parent().IsValid())
	require.Len(t, worker.Links(), 1)
	require.Equal(t, check.SpanContext(), worker.Links()[0].SpanContext)
	require.Equal(t, worker.SpanContext(), httpClient.Parent())
	require.Equal(t, httpClient.SpanContext().TraceID(), remote.TraceID())
	require.Equal(t, httpClient.SpanContext().SpanID(), remote.SpanID())
}
