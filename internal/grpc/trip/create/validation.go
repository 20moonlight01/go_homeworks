package create

import (
	"math"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
)

func requiredID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, &trip.ValidationError{Field: field, Message: "must be a UUID"}
	}
	if id == uuid.Nil {
		return uuid.Nil, &trip.ValidationError{Field: field, Message: "must be non-empty UUID"}
	}
	return id, nil
}

func validateFields(req *tripv1.CreateTripRequest) error {
	if err := validatePoint(req.GetStartPoint(), "start_point"); err != nil {
		return err
	}
	if err := validatePoint(req.GetEndPoint(), "end_point"); err != nil {
		return err
	}
	if req.Price == nil {
		return &trip.ValidationError{Field: "price", Message: "is required"}
	}
	return nil
}

func validatePoint(point *tripv1.Coordinates, field string) error {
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
	return nil
}
