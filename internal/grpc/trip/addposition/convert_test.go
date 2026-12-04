package addposition

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
)

func TestToRequest_RecordedAt(t *testing.T) {
	request := &tripv1.AddPositionRequest{
		TripId:      uuid.NewString(),
		Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
	}
	t.Run("absent timestamp", func(t *testing.T) {
		_, err := toRequest(request)
		var validation *trip.ValidationError
		require.ErrorAs(t, err, &validation)
		require.Equal(t, "recorded_at", validation.Field)
	})
	t.Run("zero Go time", func(t *testing.T) {
		request.RecordedAt = timestamppb.New(time.Time{})
		got, err := toRequest(request)
		require.NoError(t, err)
		require.True(t, got.RecordedAt.IsZero())
	})
}
