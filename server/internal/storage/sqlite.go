package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

const walSizeLimit = 1 << 20

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.checkpoint(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	statements := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
		`PRAGMA wal_autocheckpoint=256`,
		`CREATE TABLE IF NOT EXISTS premarket_runs (
			trade_date TEXT PRIMARY KEY, status TEXT NOT NULL, attempts INTEGER NOT NULL,
			updated_at INTEGER NOT NULL, payload BLOB NOT NULL
		)`,
		fmt.Sprintf(`PRAGMA journal_size_limit=%d`, walSizeLimit),
		`CREATE TABLE IF NOT EXISTS latest_quotes (
			instrument_id TEXT PRIMARY KEY,
			payload BLOB NOT NULL,
			fetched_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS quote_history (
			instrument_id TEXT NOT NULL,
			price_kind TEXT NOT NULL,
			as_of INTEGER NOT NULL,
			price REAL NOT NULL,
			change_pct REAL NOT NULL,
			source TEXT NOT NULL,
			PRIMARY KEY (instrument_id, price_kind, as_of)
		)`,
		`CREATE INDEX IF NOT EXISTS quote_history_as_of_idx ON quote_history(as_of)`,
		`CREATE TABLE IF NOT EXISTS portfolio_snapshots (
			captured_at INTEGER PRIMARY KEY,
			total_value REAL NOT NULL,
			day_change REAL NOT NULL,
			position_count INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS portfolio_state (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			payload BLOB NOT NULL,
			revision INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS response_cache (
			cache_key TEXT PRIMARY KEY,
			payload BLOB NOT NULL,
			source TEXT NOT NULL,
			fetched_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL
		)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("sqlite migrate: %w", err)
		}
	}
	return nil
}

func (s *Store) checkpoint(ctx context.Context) error {
	var busy, logFrames, checkpointedFrames int
	if err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &checkpointedFrames); err != nil {
		return fmt.Errorf("sqlite checkpoint: %w", err)
	}
	if busy != 0 {
		return fmt.Errorf("sqlite checkpoint busy: %d of %d WAL frames checkpointed", checkpointedFrames, logFrames)
	}
	return nil
}

func (s *Store) SaveQuote(ctx context.Context, quote domain.Quote) error {
	payload, err := json.Marshal(quote)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO latest_quotes(instrument_id, payload, fetched_at)
		VALUES(?, ?, ?)
		ON CONFLICT(instrument_id) DO UPDATE SET payload=excluded.payload, fetched_at=excluded.fetched_at`,
		quote.InstrumentID, payload, quote.FetchedAt.UnixMilli()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO quote_history(instrument_id, price_kind, as_of, price, change_pct, source)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(instrument_id, price_kind, as_of) DO UPDATE SET
			price=excluded.price, change_pct=excluded.change_pct, source=excluded.source`,
		quote.InstrumentID, quote.PriceKind, quote.AsOf.UnixMilli(), quote.Price, quote.ChangePercent, quote.Source); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) LatestQuote(ctx context.Context, instrumentID string) (domain.Quote, bool, error) {
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM latest_quotes WHERE instrument_id=?`, instrumentID).Scan(&payload)
	if err == sql.ErrNoRows {
		return domain.Quote{}, false, nil
	}
	if err != nil {
		return domain.Quote{}, false, err
	}
	var quote domain.Quote
	if err := json.Unmarshal(payload, &quote); err != nil {
		return domain.Quote{}, false, err
	}
	return quote, true, nil
}

func (s *Store) QuoteHistory(ctx context.Context, instrumentID string, limit int) ([]domain.HistoryPoint, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT instrument_id, price_kind, as_of, price, change_pct, source
		FROM quote_history
		WHERE instrument_id=?
		ORDER BY as_of DESC
		LIMIT ?`, instrumentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.HistoryPoint, 0, limit)
	for rows.Next() {
		var item domain.HistoryPoint
		var asOf int64
		if err := rows.Scan(&item.InstrumentID, &item.PriceKind, &asOf, &item.Price, &item.ChangePercent, &item.Source); err != nil {
			return nil, err
		}
		item.AsOf = time.UnixMilli(asOf)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SavePortfolioSnapshot(ctx context.Context, snapshot domain.PortfolioSnapshot) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO portfolio_snapshots(captured_at, total_value, day_change, position_count)
		VALUES(?, ?, ?, ?)
		ON CONFLICT(captured_at) DO UPDATE SET total_value=excluded.total_value,
			day_change=excluded.day_change, position_count=excluded.position_count`,
		snapshot.CapturedAt.UnixMilli(), snapshot.TotalValue, snapshot.DayChange, snapshot.PositionCount)
	return err
}

func (s *Store) PortfolioHistory(ctx context.Context, limit int) ([]domain.PortfolioSnapshot, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT captured_at, total_value, day_change, position_count
		FROM portfolio_snapshots
		ORDER BY captured_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.PortfolioSnapshot, 0, limit)
	for rows.Next() {
		var item domain.PortfolioSnapshot
		var capturedAt int64
		if err := rows.Scan(&capturedAt, &item.TotalValue, &item.DayChange, &item.PositionCount); err != nil {
			return nil, err
		}
		item.CapturedAt = time.UnixMilli(capturedAt)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
		items[left], items[right] = items[right], items[left]
	}
	return items, nil
}

func (s *Store) LoadPortfolio(ctx context.Context) (domain.PortfolioState, error) {
	var payload []byte
	var revision, updatedAt int64
	err := s.db.QueryRowContext(ctx, `
		SELECT payload, revision, updated_at
		FROM portfolio_state
		WHERE id=1`).Scan(&payload, &revision, &updatedAt)
	if err == sql.ErrNoRows {
		return domain.PortfolioState{Investments: []domain.PortfolioHolding{}}, nil
	}
	if err != nil {
		return domain.PortfolioState{}, err
	}
	var investments []domain.PortfolioHolding
	if err := json.Unmarshal(payload, &investments); err != nil {
		return domain.PortfolioState{}, fmt.Errorf("decode portfolio state: %w", err)
	}
	if investments == nil {
		investments = []domain.PortfolioHolding{}
	}
	return domain.PortfolioState{
		Investments: investments,
		Initialized: true,
		Revision:    revision,
		UpdatedAt:   time.UnixMilli(updatedAt),
	}, nil
}

func (s *Store) SavePortfolio(ctx context.Context, investments []domain.PortfolioHolding) (domain.PortfolioState, error) {
	if investments == nil {
		investments = []domain.PortfolioHolding{}
	}
	payload, err := json.Marshal(investments)
	if err != nil {
		return domain.PortfolioState{}, err
	}
	updatedAt := time.Now()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO portfolio_state(id, payload, revision, updated_at)
		VALUES(1, ?, 1, ?)
		ON CONFLICT(id) DO UPDATE SET
			payload=excluded.payload,
			revision=portfolio_state.revision + 1,
			updated_at=excluded.updated_at`, payload, updatedAt.UnixMilli()); err != nil {
		return domain.PortfolioState{}, err
	}
	state, err := s.LoadPortfolio(ctx)
	if err != nil {
		return domain.PortfolioState{}, err
	}
	return state, nil
}

func (s *Store) PutCache(ctx context.Context, key, source string, payload []byte, ttl time.Duration) error {
	now := time.Now()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO response_cache(cache_key, payload, source, fetched_at, expires_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(cache_key) DO UPDATE SET payload=excluded.payload, source=excluded.source,
			fetched_at=excluded.fetched_at, expires_at=excluded.expires_at`,
		key, payload, source, now.UnixMilli(), now.Add(ttl).UnixMilli())
	return err
}

func (s *Store) GetCache(ctx context.Context, key string, allowExpired bool) ([]byte, bool, bool, error) {
	var payload []byte
	var expiresAt int64
	err := s.db.QueryRowContext(ctx, `SELECT payload, expires_at FROM response_cache WHERE cache_key=?`, key).Scan(&payload, &expiresAt)
	if err == sql.ErrNoRows {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	expired := time.Now().UnixMilli() >= expiresAt
	if expired && !allowExpired {
		return nil, false, true, nil
	}
	return payload, true, expired, nil
}

func (s *Store) Stats(ctx context.Context) (map[string]int64, error) {
	result := map[string]int64{}
	for name, query := range map[string]string{
		"latestQuotes":       `SELECT COUNT(*) FROM latest_quotes`,
		"historyPoints":      `SELECT COUNT(*) FROM quote_history`,
		"portfolioSnapshots": `SELECT COUNT(*) FROM portfolio_snapshots`,
		"portfolioState":     `SELECT COUNT(*) FROM portfolio_state`,
		"cachedResponses":    `SELECT COUNT(*) FROM response_cache`,
	} {
		var count int64
		if err := s.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
			return nil, err
		}
		result[name] = count
	}
	return result, nil
}

func (s *Store) Prune(ctx context.Context, historyBefore, cacheBefore time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM quote_history WHERE as_of < ?`, historyBefore.UnixMilli()); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE captured_at < ?`, time.Now().AddDate(-5, 0, 0).UnixMilli()); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM response_cache WHERE expires_at < ?`, cacheBefore.UnixMilli()); err != nil {
		return err
	}
	return s.checkpoint(ctx)
}
