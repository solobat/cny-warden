package analysis

import (
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func number(value float64) *float64 { return &value }

func TestPortfolioAdviceCombinesValuationAndPosition(t *testing.T) {
	now := time.Date(2026, 8, 5, 12, 0, 0, 0, time.Local)
	state := domain.PortfolioState{
		Revision: 7,
		Investments: []domain.PortfolioHolding{
			{ID: "high-over", Code: "600001", Name: "高估超配", Type: "stock", Industry: "行业一", Amount: 100, CurrentPrice: number(10), TargetPercentage: 5},
			{ID: "low-under", Code: "600002", Name: "低估低配", Type: "stock", Industry: "行业二", Amount: 10, CurrentPrice: number(10), TargetPercentage: 4},
			{ID: "high-under", Code: "600003", Name: "高估低配", Type: "stock", Industry: "行业三", Amount: 10, CurrentPrice: number(10), TargetPercentage: 4},
			{ID: "no-target", Code: "600004", Name: "未设目标", Type: "stock", Industry: "行业四", Amount: 10, CurrentPrice: number(10)},
			{ID: "cash", Type: "cash", Amount: 8700},
		},
	}
	valuations := map[string]domain.ValuationAssessment{
		"600001": {Code: "600001", Score: number(85), Zone: "high", SampleSize: 700},
		"600002": {Code: "600002", Score: number(15), Zone: "low", SampleSize: 700},
		"600003": {Code: "600003", Score: number(80), Zone: "high", SampleSize: 700},
	}

	for index := range state.Investments {
		state.Investments[index].LastUpdate = &now
	}
	result := PortfolioAdvice(state, valuations, nil, now)
	byID := make(map[string]domain.PortfolioAdviceItem, len(result.Items))
	for _, item := range result.Items {
		byID[item.InvestmentID] = item
	}
	if byID["high-over"].Action != "reduce" || byID["high-over"].Urgency != "high" {
		t.Fatalf("expected high-over to reduce, got %#v", byID["high-over"])
	}
	if byID["low-under"].Action != "research" || byID["low-under"].Urgency != "medium" {
		t.Fatalf("expected low-under to require fundamental review, got %#v", byID["low-under"])
	}
	if len(byID["low-under"].EvidenceGaps) != 0 {
		t.Fatalf("deterministic advice must not prefill generic AI evidence gaps, got %#v", byID["low-under"].EvidenceGaps)
	}
	if byID["high-under"].Action != "watch" {
		t.Fatalf("expected high-under to wait, got %#v", byID["high-under"])
	}
	if byID["no-target"].Action != "set_target" {
		t.Fatalf("expected target setup, got %#v", byID["no-target"])
	}
	if byID["high-over"].TargetGapValue == nil || *byID["high-over"].TargetGapValue >= 0 || byID["high-over"].ReferenceAdjustmentQuantity != 0 {
		t.Fatalf("expected target gap, not an executable reduction quantity: %#v", byID["high-over"])
	}
	if result.Summary.ValuationCoverage != 75 {
		t.Fatalf("unexpected coverage: %v", result.Summary.ValuationCoverage)
	}
}

func TestPortfolioAdviceDoesNotTreatMissingDataAsUndervalued(t *testing.T) {
	state := domain.PortfolioState{
		Investments: []domain.PortfolioHolding{
			{ID: "missing-price", Code: "600001", Name: "缺行情", Type: "stock", Amount: 100, TargetPercentage: 20},
			{ID: "priced", Code: "600002", Name: "有行情", Type: "stock", Amount: 100, CurrentPrice: number(10), TargetPercentage: 80},
		},
	}
	result := PortfolioAdvice(state, nil, []domain.QuoteError{{Code: "600002", Message: "no valuation"}}, time.Now())
	byID := make(map[string]domain.PortfolioAdviceItem, len(result.Items))
	for _, item := range result.Items {
		byID[item.InvestmentID] = item
	}
	if byID["missing-price"].PositionState != "unpriced" || byID["missing-price"].Action == "add" {
		t.Fatalf("missing price must not become a buy signal: %#v", byID["missing-price"])
	}
	if byID["priced"].Valuation != nil || byID["priced"].Confidence != "low" || byID["priced"].ActualWeight != 0 || byID["priced"].TargetGapValue != nil || byID["priced"].Action == "reduce" {
		t.Fatalf("incomplete denominator must suppress exact weights and amounts: %#v", byID["priced"])
	}
}

func TestToleranceUsesAbsoluteAndRelativeBounds(t *testing.T) {
	if got := toleranceFor(1); got != 1 {
		t.Fatalf("small target tolerance = %v", got)
	}
	if got := toleranceFor(6); got != 2.1 {
		t.Fatalf("middle target tolerance = %v", got)
	}
	if got := toleranceFor(20); got != 3 {
		t.Fatalf("large target tolerance = %v", got)
	}
}
