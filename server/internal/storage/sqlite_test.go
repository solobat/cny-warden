package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestQuoteCacheAndHistory(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Date(2026, 8, 5, 10, 30, 0, 0, time.Local)
	quote := domain.Quote{
		InstrumentID: "CN:FUND:110003", Code: "110003", AssetType: "fund",
		Price: 2.2431, PriceKind: "nav", ChangePercent: 2.41,
		Source: "eastmoney_fund", AsOf: now, FetchedAt: now,
	}
	if err := store.SaveQuote(context.Background(), quote); err != nil {
		t.Fatal(err)
	}
	latest, found, err := store.LatestQuote(context.Background(), quote.InstrumentID)
	if err != nil || !found || latest.Price != quote.Price {
		t.Fatalf("latest quote mismatch: found=%v quote=%#v err=%v", found, latest, err)
	}
	history, err := store.QuoteHistory(context.Background(), quote.InstrumentID, 10)
	if err != nil || len(history) != 1 || history[0].PriceKind != "nav" {
		t.Fatalf("history mismatch: %#v err=%v", history, err)
	}

	if err := store.PutCache(context.Background(), "k", "test", []byte(`{"ok":true}`), time.Minute); err != nil {
		t.Fatal(err)
	}
	if payload, found, expired, err := store.GetCache(context.Background(), "k", false); err != nil || !found || expired || string(payload) != `{"ok":true}` {
		t.Fatalf("cache mismatch: %s found=%v expired=%v err=%v", payload, found, expired, err)
	}

	snapshot := domain.PortfolioSnapshot{CapturedAt: now, TotalValue: 123456, DayChange: 789, PositionCount: 3}
	if err := store.SavePortfolioSnapshot(context.Background(), snapshot); err != nil {
		t.Fatal(err)
	}
	portfolioHistory, err := store.PortfolioHistory(context.Background(), 10)
	if err != nil || len(portfolioHistory) != 1 || portfolioHistory[0].TotalValue != snapshot.TotalValue {
		t.Fatalf("portfolio history mismatch: %#v err=%v", portfolioHistory, err)
	}

	emptyPortfolio, err := store.LoadPortfolio(context.Background())
	if err != nil || emptyPortfolio.Initialized || len(emptyPortfolio.Investments) != 0 {
		t.Fatalf("unexpected empty portfolio: %#v err=%v", emptyPortfolio, err)
	}
	cost := 12.5
	savedPortfolio, err := store.SavePortfolio(context.Background(), []domain.PortfolioHolding{{
		ID: "holding-1", Code: "600000", Name: "浦发银行", Type: "stock",
		Amount: 100, AverageCost: &cost, TargetPercentage: 20,
	}})
	if err != nil || !savedPortfolio.Initialized || savedPortfolio.Revision != 1 || len(savedPortfolio.Investments) != 1 {
		t.Fatalf("unexpected saved portfolio: %#v err=%v", savedPortfolio, err)
	}
	savedPortfolio, err = store.SavePortfolio(context.Background(), []domain.PortfolioHolding{})
	if err != nil || savedPortfolio.Revision != 2 || len(savedPortfolio.Investments) != 0 {
		t.Fatalf("unexpected replaced portfolio: %#v err=%v", savedPortfolio, err)
	}
}

func TestWALIsBoundedAndCheckpointable(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	var autoCheckpoint, sizeLimit int
	if err := store.db.QueryRow(`PRAGMA wal_autocheckpoint`).Scan(&autoCheckpoint); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`PRAGMA journal_size_limit`).Scan(&sizeLimit); err != nil {
		t.Fatal(err)
	}
	if autoCheckpoint != 256 || sizeLimit != walSizeLimit {
		t.Fatalf("unexpected WAL bounds: autocheckpoint=%d sizeLimit=%d", autoCheckpoint, sizeLimit)
	}
	if err := store.checkpoint(context.Background()); err != nil {
		t.Fatal(err)
	}
}
