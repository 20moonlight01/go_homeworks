//go:build integration

package trip_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

func TestRepository_SavePosition_UpdatesLastPositionAt(t *testing.T) {
	pool := setupTestDB(t)
	r, txm := setupRepo(pool)
	ctx := context.Background()

	tr, err := domain.NewTrip(uuid.New(), uuid.New(), 55, 37, 56, 38, 100)
	require.NoError(t, err)
	tr.StartedAt = time.Now().UTC().Add(-time.Hour)

	insertTripRaw(t, pool, tr, nil)

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM trips WHERE id = $1", tr.Id)
		require.NoError(t, err)
	})

	newTime := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	oldTime := newTime.Add(-30 * time.Minute)

	var saved *domain.Position
	err = txm.Do(ctx, func(ctx context.Context) error {
		var e error
		saved, e = r.SavePosition(ctx, &domain.Position{
			TripId: tr.Id, Latitude: 55, Longitude: 37, RecordedAt: newTime,
		})
		return e
	})
	require.NoError(t, err)
	require.NotNil(t, saved)

	err = txm.Do(ctx, func(ctx context.Context) error {
		_, e := r.SavePosition(ctx, &domain.Position{
			TripId: tr.Id, Latitude: 55, Longitude: 37, RecordedAt: oldTime,
		})
		return e
	})
	require.NoError(t, err)

	fetched, err := r.GetByID(ctx, tr.Id)
	require.NoError(t, err)
	require.NotNil(t, fetched.LastPositionAt)
	assert.True(t, newTime.Equal(*fetched.LastPositionAt), "last_position_at не должен уменьшиться")
}

func TestRepository_SavePosition_RejectsMissingOrCompletedTrip(t *testing.T) {
	pool := setupTestDB(t)
	r, txm := setupRepo(pool)
	ctx := context.Background()

	completed, err := domain.NewTrip(uuid.New(), uuid.New(), 55, 37, 56, 38, 100)
	require.NoError(t, err)
	require.NoError(t, completed.Finish(time.Now().UTC()))
	insertTripRaw(t, pool, completed, nil)
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, "DELETE FROM trips WHERE id = $1", completed.Id)
		require.NoError(t, err)
	})

	for _, tc := range []struct {
		name string
		id   uuid.UUID
		want error
	}{
		{"missing", uuid.New(), domain.ErrTripNotFound},
		{"completed", completed.Id, domain.ErrTripCompleted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := txm.Do(ctx, func(txCtx context.Context) error {
				_, err := r.SavePosition(txCtx, &domain.Position{
					TripId: tc.id, Latitude: 55, Longitude: 37, RecordedAt: time.Now().UTC(),
				})
				return err
			})
			require.ErrorIs(t, err, tc.want)
			positions, err := r.ListPositions(ctx, tc.id)
			require.NoError(t, err)
			assert.Empty(t, positions)
		})
	}
	fetched, err := r.GetByID(ctx, completed.Id)
	require.NoError(t, err)
	assert.Nil(t, fetched.LastPositionAt)
}

func TestRepository_SavePosition_Rollback(t *testing.T) {
	pool := setupTestDB(t)
	r, txm := setupRepo(pool)
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		CREATE FUNCTION fail_position() RETURNS trigger AS $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM trip_positions WHERE trip_id = NEW.id) THEN
				RAISE EXCEPTION 'position must already exist';
			END IF;
			RAISE EXCEPTION 'forced failure after inserting position';
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER fail_position_trigger BEFORE UPDATE OF last_position_at ON trips
			FOR EACH ROW EXECUTE FUNCTION fail_position();
	`)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), `
			DROP TRIGGER IF EXISTS fail_position_trigger ON trips;
			DROP FUNCTION IF EXISTS fail_position();
		`)
		require.NoError(t, err)
	})

	tr, err := domain.NewTrip(uuid.New(), uuid.New(), 55, 37, 56, 38, 100)
	require.NoError(t, err)
	insertTripRaw(t, pool, tr, nil)

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM trips WHERE id = $1", tr.Id)
		require.NoError(t, err)
	})

	err = txm.Do(ctx, func(ctx context.Context) error {
		_, e := r.SavePosition(ctx, &domain.Position{
			TripId: tr.Id, Latitude: 55, Longitude: 37, RecordedAt: time.Now().UTC(),
		})
		return e
	})
	require.ErrorContains(t, err, "forced failure after inserting position")

	var posCount int
	err = pool.QueryRow(ctx, "SELECT count(*) FROM trip_positions WHERE trip_id = $1", tr.Id).Scan(&posCount)
	require.NoError(t, err)
	assert.Equal(t, 0, posCount, "trip_positions должна была откатиться")

	var lastPos *time.Time
	err = pool.QueryRow(ctx, "SELECT last_position_at FROM trips WHERE id = $1", tr.Id).Scan(&lastPos)
	require.NoError(t, err)
	assert.Nil(t, lastPos, "last_position_at не должен обновиться при откате")
}
