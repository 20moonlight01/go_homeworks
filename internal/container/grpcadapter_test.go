package container

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	grpctransport "github.com/20moonlight01/go_homeworks/internal/grpc"
	grpctrip "github.com/20moonlight01/go_homeworks/internal/grpc/trip"
	grpcAdd "github.com/20moonlight01/go_homeworks/internal/grpc/trip/addposition"
	grpcCreate "github.com/20moonlight01/go_homeworks/internal/grpc/trip/create"
	grpcFinish "github.com/20moonlight01/go_homeworks/internal/grpc/trip/finish"
	grpcGet "github.com/20moonlight01/go_homeworks/internal/grpc/trip/get"
	grpcList "github.com/20moonlight01/go_homeworks/internal/grpc/trip/listpositions"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/position/save"
)

func TestTripRPCs(t *testing.T) {
	for _, outcome := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "success", code: codes.OK},
		{name: "validation", err: &domain.ValidationError{Field: "price", Message: "invalid"}, code: codes.InvalidArgument},
		{name: "not found", err: domain.ErrTripNotFound, code: codes.NotFound},
		{name: "completed", err: domain.ErrTripCompleted, code: codes.FailedPrecondition},
		{name: "driver busy", err: domain.ErrDriverBusy, code: codes.AlreadyExists},
		{name: "internal", err: errors.New("private storage failure"), code: codes.Internal},
	} {
		t.Run(outcome.name, func(t *testing.T) {
			adapter, calls := tripRPCFixtures(t, outcome.err)
			conn := startTripRPCServer(t, adapter)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			for _, call := range calls {
				t.Run(call.name, func(t *testing.T) {
					got := call.want.ProtoReflect().New().Interface()
					err := conn.Invoke(ctx, call.method, call.req, got)
					require.Equal(t, outcome.code, status.Code(err), "%v", err)
					if outcome.code == codes.Internal {
						require.Equal(t, "Internal server error", status.Convert(err).Message())
					}
					if outcome.code == codes.OK {
						require.True(t, proto.Equal(call.want, got), "want %v, got %v", call.want, got)
						err = conn.Invoke(ctx, call.method, call.invalid, got)
						require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
					}
				})
			}
		})
	}
}

type tripRPCCall struct {
	name, method       string
	req, invalid, want proto.Message
}

func tripRPCFixtures(t *testing.T, usecaseErr error) (*grpcAdapter, []tripRPCCall) {
	t.Helper()
	id, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	active := &domain.Trip{Id: id, UserId: userID, DriverId: driverID, Status: domain.StatusActive}
	at := time.Unix(0, 0).UTC()
	completed := &domain.Trip{Id: id, UserId: userID, DriverId: driverID, FinishedAt: &at, Status: domain.StatusCompleted}
	position := &domain.Position{Id: 42, TripId: id, Latitude: 55, RecordedAt: at}
	positions := []*domain.Position{position, {Id: 84, TripId: id, Latitude: 56, RecordedAt: at.Add(time.Second)}}

	createInput := create.Request{UserId: userID, DriverId: driverID, StartLongitude: 37, EndLatitude: 56}
	addInput := save.Request{TripId: id, Latitude: 55, RecordedAt: at}
	adapter := &grpcAdapter{
		create:        grpcCreate.NewHandler(stubTripExecution(t, createInput, active, usecaseErr)),
		get:           grpcGet.NewHandler(stubTripExecution(t, id, active, usecaseErr)),
		finish:        grpcFinish.NewHandler(stubTripExecution(t, id, completed, usecaseErr)),
		addPosition:   grpcAdd.NewHandler(stubTripExecution(t, addInput, position, usecaseErr)),
		listPositions: grpcList.NewHandler(stubTripExecution(t, id, positions, usecaseErr)),
	}

	createRequest := &tripv1.CreateTripRequest{
		UserId: userID.String(), DriverId: driverID.String(), Price: proto.Int64(0),
		StartPoint: &tripv1.Coordinates{Latitude: proto.Float64(0), Longitude: proto.Float64(37)},
		EndPoint:   &tripv1.Coordinates{Latitude: proto.Float64(56), Longitude: proto.Float64(0)},
	}
	noPrice := proto.CloneOf(createRequest)
	noPrice.Price = nil
	addRequest := &tripv1.AddPositionRequest{
		TripId: id.String(), RecordedAt: &timestamppb.Timestamp{},
		Coordinates: &tripv1.Coordinates{Latitude: proto.Float64(55), Longitude: proto.Float64(0)},
	}
	noRecordedAt := proto.CloneOf(addRequest)
	noRecordedAt.RecordedAt = nil
	return adapter, []tripRPCCall{
		{"CreateTrip", tripv1.TripService_CreateTrip_FullMethodName, createRequest, noPrice, grpctrip.ToProto(active)},
		{
			"GetTrip", tripv1.TripService_GetTrip_FullMethodName,
			&tripv1.GetTripRequest{TripId: id.String()}, &tripv1.GetTripRequest{}, grpctrip.ToProto(active),
		},
		{
			"FinishTrip", tripv1.TripService_FinishTrip_FullMethodName,
			&tripv1.FinishTripRequest{TripId: id.String()}, &tripv1.FinishTripRequest{}, grpctrip.ToProto(completed),
		},
		{"AddPosition", tripv1.TripService_AddPosition_FullMethodName, addRequest, noRecordedAt, grpctrip.PositionToProto(position)},
		{
			"ListPositions", tripv1.TripService_ListPositions_FullMethodName,
			&tripv1.ListPositionsRequest{TripId: id.String()}, &tripv1.ListPositionsRequest{}, &tripv1.ListPositionsResponse{
				Positions: []*tripv1.Position{grpctrip.PositionToProto(positions[0]), grpctrip.PositionToProto(positions[1])},
			},
		},
	}
}

type tripExecution[Request, Result any] func(Request) (Result, error)

func (f tripExecution[Request, Result]) Execute(_ context.Context, req Request) (Result, error) {
	return f(req)
}

func stubTripExecution[Request, Result any](t *testing.T, expected Request, result Result, err error) tripExecution[Request, Result] {
	t.Helper()
	return func(req Request) (Result, error) {
		assert.Equal(t, expected, req)
		return result, err
	}
}

func startTripRPCServer(t *testing.T, adapter *grpcAdapter) *grpc.ClientConn {
	t.Helper()
	server, err := grpctransport.NewServer(slog.New(slog.NewJSONHandler(io.Discard, nil)), adapter)
	require.NoError(t, err)
	listener := bufconn.Listen(1 << 16)
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		require.NoError(t, <-serveDone)
	})
	conn, err := grpc.NewClient("passthrough:///bufconn", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	return conn
}
