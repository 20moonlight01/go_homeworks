package transaction

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type Manager struct {
	pool    *pgxpool.Pool
	opts    pgx.TxOptions
	timeout time.Duration
}

func NewManager(pool *pgxpool.Pool, timeout time.Duration) *Manager {
	return &Manager{
		pool:    pool,
		opts:    pgx.TxOptions{IsoLevel: pgx.ReadCommitted},
		timeout: timeout,
	}
}

func (m *Manager) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, ok := GetTxFromContext(ctx)
	if ok {
		return fn(ctx)
	}

	beginCtx, cancelBegin := context.WithTimeout(ctx, m.timeout)
	tx, err := m.pool.BeginTx(beginCtx, m.opts)
	cancelBegin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.timeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	if err := fn(PutTxIntoContext(ctx, tx)); err != nil {
		return err
	}

	commitCtx, cancelCommit := context.WithTimeout(ctx, m.timeout)
	defer cancelCommit()
	if err := tx.Commit(commitCtx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	return nil
}
