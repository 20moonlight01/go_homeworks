package trip

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
)

func ToProto(t *domain.Trip) *tripv1.Trip {
	if t == nil {
		return nil
	}
	return &tripv1.Trip{
		Id:             t.Id.String(),
		UserId:         t.UserId.String(),
		DriverId:       t.DriverId.String(),
		StartPoint:     coordinates(t.StartPoint.Latitude, t.StartPoint.Longitude),
		EndPoint:       coordinates(t.EndPoint.Latitude, t.EndPoint.Longitude),
		Price:          t.Price,
		Status:         statusToProto(t.Status),
		StartedAt:      timestamp(&t.StartedAt),
		FinishedAt:     timestamp(t.FinishedAt),
		LastPositionAt: timestamp(t.LastPositionAt),
	}
}

func PositionToProto(p *domain.Position) *tripv1.Position {
	if p == nil {
		return nil
	}
	return &tripv1.Position{
		Id:          p.Id,
		TripId:      p.TripId.String(),
		Coordinates: coordinates(p.Latitude, p.Longitude),
		RecordedAt:  timestamp(&p.RecordedAt),
	}
}

func coordinates(latitude, longitude float64) *tripv1.Coordinates {
	return &tripv1.Coordinates{Latitude: proto.Float64(latitude), Longitude: proto.Float64(longitude)}
}

func timestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(*t)
}

func statusToProto(s domain.Status) tripv1.TripStatus {
	switch s {
	case domain.StatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case domain.StatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}
