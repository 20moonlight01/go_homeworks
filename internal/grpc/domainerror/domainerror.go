package domainerror

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

func ToStatus(err error) error {
	if err == nil {
		return nil
	}
	if grpcErr, ok := err.(interface{ GRPCStatus() *status.Status }); ok {
		return grpcErr.GRPCStatus().Err()
	}
	var validation *trip.ValidationError
	switch {
	case errors.As(err, &validation):
		return status.Error(codes.InvalidArgument, validation.Error())
	case errors.Is(err, trip.ErrTripNotFound):
		return status.Error(codes.NotFound, "Trip not found")
	case errors.Is(err, trip.ErrTripCompleted):
		return status.Error(codes.FailedPrecondition, "Trip completed")
	case errors.Is(err, trip.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, "Driver already has an active trip")
	default:
		return status.Error(codes.Internal, "Internal server error")
	}
}
