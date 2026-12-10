package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tomasyang/cny-warden/server/internal/config"
	"github.com/tomasyang/cny-warden/server/internal/domain"
	"github.com/tomasyang/cny-warden/server/internal/storage"
)

func TestPremarketClockCalendarAndNoLateCatchup(t *testing.T) {
	now := time.Date(2026, 10, 1, 1, 10, 0, 0, time.UTC)
	start, cutoff := premarketWindow(now, 9, 10)
	if !start.Equal(now) || cutoff.Sub(start) != 15*time.Minute {
		t.Fatalf("wrong Shanghai window %v %v", start, cutoff)
	}
	store, err := storage.Open(filepath.Join(t.TempDir(), "state.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := New(config.Config{PremarketHour: 9, PremarketMinute: 10}, slog.New(slog.NewTextHandler(io.Discard, nil)), store)
	ctx := context.Background()
	calendar, _ := json.Marshal([]domain.TradingDay{{Date: "20261001", Open: false}})
	_ = store.PutCache(ctx, "premarket:calendar", "test", calendar, time.Hour)
	day, err := s.premarketTradingDay(ctx, now)
	if err != nil || day.Open {
		t.Fatalf("closed weekday %v %v", day, err)
	}
	s.premarketTick(ctx, now.Add(15*time.Minute))
	if _, found, _ := store.PremarketRun(ctx, "20261001"); found {
		t.Fatal("late tick must not claim or send")
	}
	s.premarketTick(ctx, now.Add(-time.Minute))
	if _, found, _ := store.PremarketRun(ctx, "20261001"); found {
		t.Fatal("early tick must not claim or send")
	}
	// Cached calendar missing the requested day cannot silently become a weekday.
	if _, err = s.premarketTradingDay(ctx, now.AddDate(0, 0, 1)); err == nil {
		t.Fatal("unknown calendar must fail closed")
	}
	// Future fixture keeps the production deadline valid without a real send.
	future := time.Date(2099, 10, 1, 9, 10, 0, 0, shanghai)
	calendar, _ = json.Marshal([]domain.TradingDay{{Date: "20991001", Open: false}})
	_ = store.PutCache(ctx, "premarket:calendar", "test", calendar, time.Hour)
	s.premarketTick(ctx, future)
	run, found, err := store.PremarketRun(ctx, "20991001")
	if err != nil || !found || run.Status != "closed" {
		t.Fatalf("closed session reached delivery pipeline: %+v %v", run, err)
	}
}

func TestPremarketContentHonorsCashFreshnessAndStocksOnly(t *testing.T) {
	now := time.Now()
	day := domain.TradingDay{Date: "20261211", PreviousDate: "20261210", Open: true}
	advice, review := decisionFixture()
	applyPortfolioDecisionGuards(&review, advice)
	run := renderPremarket(now, day, advice, review)
	if !strings.Contains(run.Title, "加仓候选") || !strings.Contains(run.Body, "研究上限") {
		t.Fatalf("candidate missing %s", run.Body)
	}
	review.Stale = true
	run = renderPremarket(now, day, advice, review)
	if strings.Contains(run.Body, "候选｜") || !strings.Contains(run.Body, "质地复核缺失或过期") {
		t.Fatal("stale model generated buys")
	}
	review.Stale = false
	advice.Summary.PricesReady = false
	run = renderPremarket(now, day, advice, review)
	if strings.Contains(run.Body, "候选｜") || !strings.Contains(run.Title, "暂缓操作") {
		t.Fatal("stale prices generated action")
	}
	advice.Summary.PricesReady = true
	advice.Summary.AvailableCash = 0
	run = renderPremarket(now, day, advice, review)
	if strings.Contains(run.Body, "候选｜") {
		t.Fatal("no cash should block rendering even an old add action")
	}
	advice.Summary.AvailableCash = 5000
	advice.Items[0].AssetType = "fund"
	advice.Items[1].AssetType = "etf"
	run = renderPremarket(now, day, advice, review)
	if strings.Contains(run.Body, "候选｜") {
		t.Fatal("fund buy leaked into notification")
	}
	advice.Summary.AvailableCash = 0
	review.Items = nil
	run = renderPremarket(now, day, advice, review)
	if !strings.Contains(run.Body, "未入账") {
		t.Fatal("external capital should not be invented")
	}
}

func TestPremarketPayloadSizeAndRiskVisibility(t *testing.T) {
	advice, review := decisionFixture()
	for i := 0; i < 100; i++ {
		item := review.Items[0]
		item.Action = "reduce"
		item.Name = strings.Repeat("茅台", 40)
		review.Items = append(review.Items, item)
	}
	run := renderPremarket(time.Now(), domain.TradingDay{Date: "20261211"}, advice, review)
	if len(run.Body) > 3200 || !utf8.ValidString(run.Body) || !strings.Contains(run.Title, "减仓风险") || !strings.Contains(run.Body, "不自动下单") {
		t.Fatal("invalid or unsafe truncated payload")
	}
}
