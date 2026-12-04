//go:build integration

package trip_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/infra/postgres/transaction"
	repo "github.com/20moonlight01/go_homeworks/internal/repository/trip"
)

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Fatal("DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(context.Background(), dbURL)
	require.NoError(t, err)

	t.Cleanup(pool.Close)
	return pool
}

func setupRepo(pool *pgxpool.Pool) (*repo.Repository, transaction.TxManager) {
	const timeout = 5 * time.Second
	txm := transaction.NewManager(pool, timeout)
	r := repo.NewRepository(pool, timeout)
	return r, txm
}

func TestRepository_SaveAndGet(t *testing.T) {
	pool := setupTestDB(t)

	r, txm := setupRepo(pool)
	ctx := context.Background()

	tr, err := trip.NewTrip(uuid.New(), uuid.New(), 55.0, 37.0, 56.0, 38.0, 100)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM trips WHERE id = $1", tr.Id)
		require.NoError(t, err)
	})

	err = txm.Do(ctx, func(ctx context.Context) error {
		return r.Save(ctx, tr)
	})
	require.NoError(t, err)

	fetched, err := r.GetByID(ctx, tr.Id)
	require.NoError(t, err)

	assert.Equal(t, tr.Id, fetched.Id)
	assert.Equal(t, tr.Status, fetched.Status)
}

func TestRepository_Save_TransactionRollback(t *testing.T) {
	pool := setupTestDB(t)

	r, txm := setupRepo(pool)
	ctx := context.Background()

	tr, err := trip.NewTrip(uuid.New(), uuid.New(), 55.0, 37.0, 56.0, 38.0, 100)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM trips WHERE id = $1", tr.Id)
		require.NoError(t, err)
	})

	_, err = pool.Exec(ctx, `
		CREATE FUNCTION fail_trip_history_for_rollback() RETURNS trigger AS $$
		BEGIN
			IF NEW.trip_id::text = current_setting('tripgo.test_rollback_trip', true) THEN
				IF NOT EXISTS (SELECT 1 FROM trips WHERE id = NEW.trip_id) THEN
					RAISE EXCEPTION 'trip must already exist';
				END IF;
				RAISE EXCEPTION 'forced history insert failure';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER fail_trip_history_for_rollback BEFORE INSERT ON trip_status_history
			FOR EACH ROW EXECUTE FUNCTION fail_trip_history_for_rollback();
	`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `
			DROP TRIGGER fail_trip_history_for_rollback ON trip_status_history;
			DROP FUNCTION fail_trip_history_for_rollback();
		`)
		require.NoError(t, err)
	})

	err = txm.Do(ctx, func(txCtx context.Context) error {
		exec := transaction.GetExecutor(txCtx, pool)
		_, err := exec.Exec(txCtx, "SELECT set_config('tripgo.test_rollback_trip', $1, true)", tr.Id.String())
		require.NoError(t, err)
		return r.Save(txCtx, tr)
	})
	require.ErrorContains(t, err, "forced history insert failure")

	var count int
	err = pool.QueryRow(ctx, "SELECT count(*) FROM trips WHERE id = $1", tr.Id).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count, "Транзакция должна была откатиться")

	var historyCount int
	err = pool.QueryRow(ctx, "SELECT count(*) FROM trip_status_history WHERE trip_id = $1", tr.Id).Scan(&historyCount)
	require.NoError(t, err)
	assert.Equal(t, 0, historyCount, "История тоже должна была откатиться")
}

func TestRepository_Save_DriverBusy(t *testing.T) {
	pool := setupTestDB(t)

	r, txm := setupRepo(pool)
	ctx := context.Background()

	driverID := uuid.New()

	tr1, _ := trip.NewTrip(uuid.New(), driverID, 55.0, 37.0, 56.0, 38.0, 100)
	tr2, _ := trip.NewTrip(uuid.New(), driverID, 55.0, 37.0, 56.0, 38.0, 100)

	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM trips WHERE id IN ($1, $2)", tr1.Id, tr2.Id)
		require.NoError(t, err)
	})

	err := txm.Do(ctx, func(ctx context.Context) error {
		return r.Save(ctx, tr1)
	})
	require.NoError(t, err)

	err = txm.Do(ctx, func(ctx context.Context) error {
		return r.Save(ctx, tr2)
	})

	require.Error(t, err)
	assert.ErrorIs(t, err, trip.ErrDriverBusy)
}
