package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func (s *Store) PremarketRun(ctx context.Context, date string) (domain.PremarketRun, bool, error) {
	var run domain.PremarketRun
	var payload []byte
	var updated int64
	err := s.db.QueryRowContext(ctx, `SELECT payload, status, attempts, updated_at FROM premarket_runs WHERE trade_date=?`, date).Scan(&payload, &run.Status, &run.Attempts, &updated)
	if err == sql.ErrNoRows {
		return run, false, nil
	}
	if err != nil {
		return run, false, err
	}
	// Claim updates columns atomically; overlay these onto the previous payload.
	status, attempts := run.Status, run.Attempts
	if err = json.Unmarshal(payload, &run); err != nil {
		return run, false, err
	}
	run.Date, run.Status, run.Attempts, run.UpdatedAt = date, status, attempts, time.UnixMilli(updated)
	return run, true, err
}

func (s *Store) ClaimPremarketRun(ctx context.Context, date string, now time.Time) (bool, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO premarket_runs(trade_date,status,attempts,updated_at,payload) VALUES(?,'preparing',1,?,'{}')
		ON CONFLICT(trade_date) DO UPDATE SET status='preparing', attempts=attempts+1, updated_at=excluded.updated_at
		WHERE attempts < 4 AND ((status='failed' AND updated_at <= ?) OR (status='preparing' AND updated_at <= ?))`, date, now.UnixMilli(), now.Add(-2*time.Minute).UnixMilli(), now.Add(-4*time.Minute).UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *Store) SavePremarketRun(ctx context.Context, run domain.PremarketRun) error {
	payload, err := json.Marshal(run)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE premarket_runs SET status=?,updated_at=?,payload=? WHERE trade_date=? AND attempts=?`, run.Status, run.UpdatedAt.UnixMilli(), payload, run.Date, run.Attempts)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows != 1 {
		return errors.New("premarket claim no longer owned")
	}
	return err
}
