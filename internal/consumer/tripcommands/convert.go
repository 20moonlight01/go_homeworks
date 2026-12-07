package tripcommands

import (
	"time"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

type coordinates struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type createTripCommand struct {
	CommandID uuid.UUID    `json:"command_id"`
	UserID    uuid.UUID    `json:"user_id"`
	DriverID  uuid.UUID    `json:"driver_id"`
	Start     *coordinates `json:"start_point"`
	End       *coordinates `json:"end_point"`
	Price     *int64       `json:"price"`
	IssuedAt  time.Time    `json:"issued_at"`
}

func toRequest(cmd createTripCommand) create.Request {
	return create.Request{
		UserId:         cmd.UserID,
		DriverId:       cmd.DriverID,
		StartLatitude:  *cmd.Start.Latitude,
		StartLongitude: *cmd.Start.Longitude,
		EndLatitude:    *cmd.End.Latitude,
		EndLongitude:   *cmd.End.Longitude,
		Price:          *cmd.Price,
	}
}
