package push

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/20moonlight01/go_homeworks/internal/infra/retry"
)

func pushRetryDecision(err error, headers, trailers metadata.MD) retry.Decision {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded:
		return retry.Decision{Retry: true}
	case codes.ResourceExhausted:
		for _, md := range []metadata.MD{headers, trailers} {
			for _, value := range md.Get("retry-after") {
				if delay, ok := parseRetryAfter(value, time.Now()); ok {
					return retry.Decision{Retry: true, After: &delay}
				}
			}
		}
		return retry.Decision{Retry: true}
	default:
		return retry.Decision{}
	}
}

func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	seconds, err := strconv.ParseUint(value, 10, 64)
	switch {
	case errors.Is(err, strconv.ErrRange) || seconds > math.MaxInt64/uint64(time.Second):
		return time.Duration(math.MaxInt64), true
	case err == nil:
		return time.Duration(seconds) * time.Second, true
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(0, at.Sub(now)), true
	}
	return 0, false
}
