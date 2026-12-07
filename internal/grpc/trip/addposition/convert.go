package addposition

import (
	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/position/save"
)

func toRequest(req *tripv1.AddPositionRequest) (save.Request, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return save.Request{}, &trip.ValidationError{Field: "trip_id", Message: "must be a UUID"}
	}
	if err := validateFields(req); err != nil {
		return save.Request{}, err
	}
	return save.Request{
		TripId:     id,
		Latitude:   req.Coordinates.GetLatitude(),
		Longitude:  req.Coordinates.GetLongitude(),
		RecordedAt: req.RecordedAt.AsTime(),
	}, nil
}
