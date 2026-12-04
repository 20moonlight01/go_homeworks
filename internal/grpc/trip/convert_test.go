package trip_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip"
)

func TestToProto(t *testing.T) {
	require.Nil(t, trip.ToProto(nil))
	empty := trip.ToProto(&domain.Trip{FinishedAt: new(time.Time), LastPositionAt: new(time.Time)})
	require.NotNil(t, empty.StartedAt)
	require.True(t, empty.StartedAt.AsTime().IsZero())
	require.NotNil(t, empty.FinishedAt)
	require.True(t, empty.FinishedAt.AsTime().IsZero())
	require.NotNil(t, empty.LastPositionAt)
	require.True(t, empty.LastPositionAt.AsTime().IsZero())
	require.Equal(t, tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED, empty.Status)
	active := trip.ToProto(&domain.Trip{Status: domain.StatusActive})
	require.Equal(t, tripv1.TripStatus_TRIP_STATUS_ACTIVE, active.Status)
	require.Nil(t, active.FinishedAt)
	require.Nil(t, active.LastPositionAt)

	started := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	lastPosition := started.Add(time.Minute)
	finished := started.Add(time.Hour)
	ride := &domain.Trip{
		Id: uuid.New(), UserId: uuid.New(), DriverId: uuid.New(),
		StartPoint: domain.Point{Latitude: 0, Longitude: 20}, EndPoint: domain.Point{Latitude: 30, Longitude: 40},
		Price: 100, Status: domain.StatusCompleted, StartedAt: started, FinishedAt: &finished, LastPositionAt: &lastPosition,
	}
	got := trip.ToProto(ride)
	require.Equal(t, ride.Id.String(), got.Id)
	require.Equal(t, ride.UserId.String(), got.UserId)
	require.Equal(t, ride.DriverId.String(), got.DriverId)
	require.Equal(t, ride.Price, got.Price)
	require.Equal(t, tripv1.TripStatus_TRIP_STATUS_COMPLETED, got.Status)
	require.Equal(t, started, got.StartedAt.AsTime())
	require.Equal(t, finished, got.FinishedAt.AsTime())
	require.Equal(t, lastPosition, got.LastPositionAt.AsTime())
	require.NotNil(t, got.StartPoint.Latitude, "zero latitude must be present")
	require.Equal(t, ride.StartPoint.Latitude, got.StartPoint.GetLatitude())
	require.Equal(t, ride.StartPoint.Longitude, got.StartPoint.GetLongitude())
	require.Equal(t, ride.EndPoint.Latitude, got.EndPoint.GetLatitude())
	require.Equal(t, ride.EndPoint.Longitude, got.EndPoint.GetLongitude())
}

func TestPositionToProto(t *testing.T) {
	require.Nil(t, trip.PositionToProto(nil))
	zeroRecordedAt := trip.PositionToProto(&domain.Position{}).RecordedAt
	require.NotNil(t, zeroRecordedAt)
	require.True(t, zeroRecordedAt.AsTime().IsZero())

	at := time.Unix(0, 0).UTC()
	position := &domain.Position{Id: 42, TripId: uuid.New(), Latitude: 55, RecordedAt: at}
	got := trip.PositionToProto(position)
	require.Equal(t, position.Id, got.Id)
	require.Equal(t, position.TripId.String(), got.TripId)
	require.Equal(t, position.Latitude, got.Coordinates.GetLatitude())
	require.NotNil(t, got.Coordinates.Longitude)
	require.Zero(t, got.Coordinates.GetLongitude())
	require.NotNil(t, got.RecordedAt)
	require.Equal(t, at, got.RecordedAt.AsTime())
}
