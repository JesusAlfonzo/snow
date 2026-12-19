package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"snow/backend/db/sqlc"
)

// TxRunner executes a unit of work inside an ACID database transaction.
type TxRunner interface {
	WithTx(ctx context.Context, fn func(q sqlc.Querier) error) error
}

// PGXTxRunner executes transactions using pgxpool.Pool and pgx.Tx.
type PGXTxRunner struct {
	pool *pgxpool.Pool
}

func NewPGXTxRunner(pool *pgxpool.Pool) *PGXTxRunner {
	return &PGXTxRunner{pool: pool}
}

func (r *PGXTxRunner) WithTx(ctx context.Context, fn func(q sqlc.Querier) error) (err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin pgx transaction: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				panic(fmt.Errorf("%v (rollback error: %w)", p, rbErr))
			}
			panic(p)
		}
		if err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = fmt.Errorf("%w (rollback error: %v)", err, rbErr)
			}
		}
	}()

	queries := sqlc.New(tx)
	if err = fn(queries); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit pgx transaction: %w", err)
	}

	return nil
}
