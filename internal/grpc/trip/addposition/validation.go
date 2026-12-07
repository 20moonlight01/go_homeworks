package addposition

import (
	"math"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
)

func validateFields(req *tripv1.AddPositionRequest) error {
	const field = "coordinates"
	point := req.GetCoordinates()
	if point == nil {
		return &trip.ValidationError{Field: field, Message: "is required"}
	}
	if point.Latitude == nil || point.Longitude == nil {
		return &trip.ValidationError{Field: field, Message: "latitude and longitude are required"}
	}
	lat, lon := point.GetLatitude(), point.GetLongitude()
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) {
		return &trip.ValidationError{Field: field, Message: "latitude and longitude must be finite"}
	}
	if err := req.GetRecordedAt().CheckValid(); err != nil {
		return &trip.ValidationError{Field: "recorded_at", Message: "must be a valid timestamp"}
	}
	return nil
}
