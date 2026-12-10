package analysis

import (
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestBuyScreenRequiresFreshCompleteStockDataAndCash(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.Local)
	for _, test := range []struct {
		name   string
		change func(*domain.PortfolioState, *domain.ValuationAssessment)
		want   bool
	}{
		{"eligible", func(_ *domain.PortfolioState, _ *domain.ValuationAssessment) {}, true},
		{"stale quote", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].PriceStale = true }, false},
		{"old quote", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) {
			old := now.Add(-73 * time.Hour)
			s.Investments[0].LastUpdate = &old
		}, false},
		{"missing timestamp", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].LastUpdate = nil }, false},
		{"fund", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].Type = "fund" }, false},
		{"ETF", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].Type = "etf" }, false},
		{"zero cash", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[1].Amount = 0 }, false},
		{"cash fully reserved", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[1].TargetPercentage = 99 }, false},
		{"missing target", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].TargetPercentage = 0 }, false},
		{"balanced", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].TargetPercentage = 2 }, false},
		{"unknown industry", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) { s.Investments[0].Industry = "" }, false},
		{"missing peer price", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) {
			s.Investments = append(s.Investments, domain.PortfolioHolding{ID: "missing", Type: "stock", Amount: 100})
		}, false},
		{"duplicate ID", func(s *domain.PortfolioState, _ *domain.ValuationAssessment) {
			s.Investments[1].ID = s.Investments[0].ID
		}, false},
		{"missing valuation date", func(_ *domain.PortfolioState, v *domain.ValuationAssessment) { v.TradeDate = "" }, false},
		{"old valuation", func(_ *domain.PortfolioState, v *domain.ValuationAssessment) { v.TradeDate = "20261101" }, false},
		{"stale valuation", func(_ *domain.PortfolioState, v *domain.ValuationAssessment) { v.Warning = "缓存过期" }, false},
		{"thin sample", func(_ *domain.PortfolioState, v *domain.ValuationAssessment) { v.SampleSize = 30 }, false},
		{"conflicting percentiles", func(_ *domain.PortfolioState, v *domain.ValuationAssessment) { v.PEPercentile = number(95) }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := domain.PortfolioState{Investments: []domain.PortfolioHolding{
				{ID: "stock", Code: "600000", Type: "stock", Industry: "银行", Amount: 200, CurrentPrice: number(10), LastUpdate: &now, TargetPercentage: 5},
				{ID: "cash", Type: "cash", Amount: 98000},
			}}
			v := domain.ValuationAssessment{Code: "600000", Zone: "low", Score: number(20), PEPercentile: number(20), PBPercentile: number(20), SampleSize: 500, TradeDate: "20261210", UpdatedAt: now}
			test.change(&state, &v)
			advice := PortfolioAdvice(state, map[string]domain.ValuationAssessment{"600000": v}, nil, now)
			for _, item := range advice.Items {
				if item.InvestmentID == "stock" && item.AssetType != "cash" {
					if item.BuyEligible != test.want {
						t.Fatalf("eligible=%v; reasons=%v", item.BuyEligible, item.BuyBlockedReasons)
					}
					if item.ReferenceAdjustmentValue != 0 || item.ReferenceAdjustmentQuantity != 0 {
						t.Fatal("screen generated a trading amount")
					}
					if !advice.Summary.PricesReady && item.TargetGapValue != nil {
						t.Fatal("invalid prices generated a precise target gap")
					}
				}
			}
		})
	}
}

func TestSingleStockHardLimitDoesNotFollowTarget(t *testing.T) {
	now := time.Now()
	for _, target := range []float64{0, 15, 30} {
		state := domain.PortfolioState{Investments: []domain.PortfolioHolding{
			{ID: "stock", Code: "600000", Type: "stock", Amount: 1500, CurrentPrice: number(10), LastUpdate: &now, TargetPercentage: target},
			{ID: "cash", Type: "cash", Amount: 85000},
		}}
		advice := PortfolioAdvice(state, nil, nil, now)
		if advice.Items[0].Action != "reduce" || advice.Items[0].BuyEligible {
			t.Fatalf("target=%v bypassed fixed hard limit: %#v", target, advice.Items[0])
		}
	}
}

func TestCashValidationRejectsNegativeBalance(t *testing.T) {
	if _, ok := holdingPrice(domain.PortfolioHolding{Type: "cash", Amount: -1}); ok {
		t.Fatal("negative cash treated as usable")
	}
}
