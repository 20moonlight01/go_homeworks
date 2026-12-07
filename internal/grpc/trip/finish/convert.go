package finish

import (
	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
)

func toTripID(req *tripv1.FinishTripRequest) (uuid.UUID, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return uuid.Nil, &trip.ValidationError{Field: "trip_id", Message: "must be a UUID"}
	}
	return id, nil
}
