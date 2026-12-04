package kafka

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

const tripCompletedType = "trip.completed"

type tripCompletedEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

func tripCompletedMessage(topic string, t *trip.Trip) (kafkago.Message, error) {
	if t.FinishedAt == nil {
		return kafkago.Message{}, errors.New("trip has no finish time")
	}

	event := tripCompletedEvent{
		EventID:    uuid.New(),
		EventType:  tripCompletedType,
		TripID:     t.Id,
		UserID:     t.UserId,
		DriverID:   t.DriverId,
		Price:      t.Price,
		StartedAt:  t.StartedAt.UTC(),
		FinishedAt: t.FinishedAt.UTC(),
		OccurredAt: time.Now().UTC(),
	}
	value, err := json.Marshal(event)
	if err != nil {
		return kafkago.Message{}, fmt.Errorf("marshal event: %w", err)
	}
	return kafkago.Message{
		Topic: topic,
		Key:   []byte(event.TripID.String()),
		Value: value,
		Headers: []kafkago.Header{
			{Key: "event_type", Value: []byte(event.EventType)},
			{Key: "event_id", Value: []byte(event.EventID.String())},
			{Key: "content-type", Value: []byte("application/json")},
		},
	}, nil
}
