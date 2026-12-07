package create

import (
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

func toRequest(req *tripv1.CreateTripRequest) (create.Request, error) {
	userID, err := requiredID(req.GetUserId(), "user_id")
	if err != nil {
		return create.Request{}, err
	}
	driverID, err := requiredID(req.GetDriverId(), "driver_id")
	if err != nil {
		return create.Request{}, err
	}
	if err := validateFields(req); err != nil {
		return create.Request{}, err
	}
	return create.Request{
		UserId:         userID,
		DriverId:       driverID,
		StartLatitude:  req.StartPoint.GetLatitude(),
		StartLongitude: req.StartPoint.GetLongitude(),
		EndLatitude:    req.EndPoint.GetLatitude(),
		EndLongitude:   req.EndPoint.GetLongitude(),
		Price:          req.GetPrice(),
	}, nil
}
