package listpositions

import (
	"github.com/google/uuid"

	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip"
)

func toTripID(req *tripv1.ListPositionsRequest) (uuid.UUID, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return uuid.Nil, &domain.ValidationError{Field: "trip_id", Message: "must be a UUID"}
	}
	return id, nil
}

func toResponse(positions []*domain.Position) *tripv1.ListPositionsResponse {
	result := make([]*tripv1.Position, 0, len(positions))
	for _, p := range positions {
		result = append(result, trip.PositionToProto(p))
	}
	return &tripv1.ListPositionsResponse{Positions: result}
}
