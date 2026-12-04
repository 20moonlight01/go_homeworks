package tripcommands_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/consumer/tripcommands"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

func commandJSONFields(commandID, userID, driverID uuid.UUID) map[string]any {
	return map[string]any{
		"command_id": commandID, "user_id": userID, "driver_id": driverID,
		"start_point": map[string]float64{"latitude": 0, "longitude": 37},
		"end_point":   map[string]float64{"latitude": 56, "longitude": 0},
		"price":       0, "issued_at": time.Now().UTC(),
	}
}

func TestHandler_PassesValidCommandToCreateUsecase(t *testing.T) {
	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	uc := NewMockcreateUsecase(gomock.NewController(t))
	h := tripcommands.NewHandler(uc)
	body, err := json.Marshal(commandJSONFields(commandID, userID, driverID))
	require.NoError(t, err)
	req := create.Request{UserId: userID, DriverId: driverID, StartLongitude: 37, EndLatitude: 56}
	uc.EXPECT().ExecuteCommand(t.Context(), commandID, req).Return(true, nil)

	created, err := h.Handle(t.Context(), body)
	require.NoError(t, err)
	require.True(t, created)
}
