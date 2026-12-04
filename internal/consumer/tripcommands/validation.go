package tripcommands

import (
	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

func validate(cmd createTripCommand) error {
	const required = "is required"
	const nonEmptyUUID = "must be non-empty uuid"
	switch {
	case cmd.CommandID == uuid.Nil:
		return &trip.ValidationError{Field: "command_id", Message: nonEmptyUUID}
	case cmd.UserID == uuid.Nil:
		return &trip.ValidationError{Field: "user_id", Message: nonEmptyUUID}
	case cmd.DriverID == uuid.Nil:
		return &trip.ValidationError{Field: "driver_id", Message: nonEmptyUUID}
	case cmd.Start == nil:
		return &trip.ValidationError{Field: "start_point", Message: required}
	case cmd.Start.Latitude == nil:
		return &trip.ValidationError{Field: "start_point.latitude", Message: required}
	case cmd.Start.Longitude == nil:
		return &trip.ValidationError{Field: "start_point.longitude", Message: required}
	case cmd.End == nil:
		return &trip.ValidationError{Field: "end_point", Message: required}
	case cmd.End.Latitude == nil:
		return &trip.ValidationError{Field: "end_point.latitude", Message: required}
	case cmd.End.Longitude == nil:
		return &trip.ValidationError{Field: "end_point.longitude", Message: required}
	case cmd.Price == nil:
		return &trip.ValidationError{Field: "price", Message: required}
	case cmd.IssuedAt.IsZero():
		return &trip.ValidationError{Field: "issued_at", Message: required}
	}
	if _, offset := cmd.IssuedAt.Zone(); offset != 0 {
		return &trip.ValidationError{Field: "issued_at", Message: "must be in UTC"}
	}
	return nil
}
