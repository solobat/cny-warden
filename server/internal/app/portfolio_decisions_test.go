package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"path/filepath"
	"testing"
	"time"

	portfolioanalysis "github.com/tomasyang/cny-warden/server/internal/analysis"
	"github.com/tomasyang/cny-warden/server/internal/config"
	"github.com/tomasyang/cny-warden/server/internal/domain"
	"github.com/tomasyang/cny-warden/server/internal/storage"
)

func decisionNumber(n float64) *float64 { return &n }

func supportedReview(id string) domain.PortfolioAIItem {
	dimensions := defaultQualityDimensions("stock")
	for i := range dimensions {
		dimensions[i].Status = "supported"
	}
	return domain.PortfolioAIItem{InvestmentID: id, Code: id, Action: "add", QualityRating: "A", Confidence: "high", Dimensions: dimensions, ReferenceValue: 999999}
}

func decisionFixture() (domain.PortfolioAdvice, domain.PortfolioAIAnalysis) {
	advice := domain.PortfolioAdvice{
		GeneratedAt: time.Now(), PortfolioRevision: 12,
		Summary:     domain.PortfolioAdviceSummary{PricesReady: true, TotalValue: 100000, CashBalance: 20000, CashReserve: 15000, AvailableCash: 5000},
		Methodology: domain.PortfolioAdviceMethodology{SingleStockAddLimit: 5, SingleStockHardLimit: 8, IndustryHardLimit: 25, FeeBufferRate: 0.003},
	}
	review := domain.PortfolioAIAnalysis{GeneratedAt: time.Now()}
	for _, id := range []string{"a", "b"} {
		advice.Items = append(advice.Items, domain.PortfolioAdviceItem{InvestmentID: id, Code: id, AssetType: "stock", Industry: id,
			MarketValue: 1000, ActualWeight: 1, IndustryWeight: 1, TargetWeight: 5, TargetGapValue: decisionNumber(4000), BuyEligible: true,
			PositionState: "underweight", Action: "research", WeightsReliable: true, Valuation: &domain.ValuationAssessment{Zone: "low"}})
		review.Items = append(review.Items, supportedReview(id))
	}
	return advice, review
}

func TestDecisionBudgetIsSharedAndIncludesFees(t *testing.T) {
	advice, review := decisionFixture()
	applyPortfolioDecisionGuards(&review, advice)
	total := 0.0
	for _, item := range review.Items {
		if item.ResearchBudget <= 0 || item.Action != "add" || item.ReferenceValue != 0 {
			t.Fatalf("unexpected candidate: %#v", item)
		}
		total += item.ResearchBudget
	}
	if total*(1+advice.Methodology.FeeBufferRate) > advice.Summary.AvailableCash {
		t.Fatalf("overspent cash: %f", total)
	}
	if math.Abs(review.Items[0].ResearchBudget-review.Items[1].ResearchBudget) > 0.01 {
		t.Fatal("equal candidates should share the budget")
	}
	advice.Summary.AvailableCash = 0
	applyPortfolioDecisionGuards(&review, advice)
	for _, item := range review.Items {
		if item.ResearchBudget != 0 || item.Action == "add" {
			t.Fatal("zero cash retained an add")
		}
	}
}

func TestDecisionBudgetChecksCombinedIndustryAndIssuerExposure(t *testing.T) {
	for _, sameIssuer := range []bool{false, true} {
		advice, review := decisionFixture()
		advice.Summary.AvailableCash = 50000
		for i := range advice.Items {
			advice.Items[i].Industry = "shared"
		}
		if sameIssuer {
			advice.Items[1].Code = advice.Items[0].Code
			review.Items[1].Code = advice.Items[0].Code
		} else {
			advice.Items = append(advice.Items, domain.PortfolioAdviceItem{InvestmentID: "background", Code: "other", AssetType: "stock", Industry: "shared", MarketValue: 22000, Action: "reduce"})
		}
		applyPortfolioDecisionGuards(&review, advice)
		added := 0.0
		for _, item := range review.Items {
			added += item.ResearchBudget
		}
		postTotal := advice.Summary.TotalValue - added*advice.Methodology.FeeBufferRate
		limit, existing := 0.25, 24000.0
		if sameIssuer {
			limit, existing = 0.05, 2000
		}
		if added <= 0 || (existing+added)/postTotal > limit+1e-9 {
			t.Fatalf("joint exposure breached: sameIssuer=%v added=%f", sameIssuer, added)
		}
	}
}

func TestDecisionGuardsRejectAQualityWhenMechanicalScreenFails(t *testing.T) {
	for _, scenario := range []string{"high", "balanced", "unset", "unpriced", "fund", "stale review", "missing quality", "broken"} {
		t.Run(scenario, func(t *testing.T) {
			advice, review := decisionFixture()
			advice.Items, review.Items = advice.Items[:1], review.Items[:1]
			switch scenario {
			case "stale review":
				review.Stale = true
			case "missing quality":
				review.Items[0].Dimensions = nil
			case "broken":
				review.Items[0].Dimensions[0].Status = "broken"
			case "fund":
				advice.Items[0].AssetType = "fund"
			default:
				advice.Items[0].BuyEligible = false
				advice.Items[0].PositionState = scenario
				if scenario == "high" {
					advice.Items[0].Valuation.Zone = "high"
				}
				if scenario == "unpriced" {
					advice.Summary.PricesReady = false
				}
			}
			applyPortfolioDecisionGuards(&review, advice)
			if review.Items[0].Action == "add" || review.Items[0].ResearchBudget != 0 || review.Items[0].ReferenceValue != 0 {
				t.Fatalf("unsafe add: %#v", review.Items[0])
			}
		})
	}
}

func TestMissingAndFailedAIItemsCannotWeakenReduction(t *testing.T) {
	advice, _ := decisionFixture()
	advice.Items = advice.Items[:1]
	advice.Items[0].Action = "reduce"
	result, err := normalizeAIOutput([]byte(`{"summary":"omitted","items":[]}`), advice, "test", 12, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if result.Items[0].Action != "reduce" {
		t.Fatal("omission weakened reduce")
	}
	failed := failedSecurityAIItem(advice.Items[0])
	if failed.Action != "reduce" {
		t.Fatal("failure weakened reduce")
	}
	// An unavailable model for every stock must still return deterministic risks.
	service := newDecisionService(t)
	result, err = service.analyzePortfolioBySecurity(context.Background(), advice, domain.PortfolioState{Revision: 12}, nil, true)
	if err != nil || result.Items[0].Action != "reduce" {
		t.Fatalf("all-failure fallback lost risk: %#v %v", result, err)
	}
}

func newDecisionService(t *testing.T) *Service {
	t.Helper()
	store, err := storage.Open(filepath.Join(t.TempDir(), "decisions.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return New(config.Config{MaxConcurrency: 1, RequestTimeout: time.Second}, slog.New(slog.NewTextHandler(io.Discard, nil)), store)
}

func TestCachedReviewRepricesCurrentPortfolioAndPreservesResearchDate(t *testing.T) {
	s := newDecisionService(t)
	ctx, now := context.Background(), time.Now()
	holdings := []domain.PortfolioHolding{
		{ID: "a", Code: "600000", Type: "stock", Industry: "银行", Amount: 200, CurrentPrice: decisionNumber(10), TargetPercentage: 5, LastUpdate: &now},
		{ID: "cash", Type: "cash", Amount: 98000},
	}
	state, err := s.store.SavePortfolio(ctx, holdings)
	if err != nil {
		t.Fatal(err)
	}
	v := domain.ValuationAssessment{Code: "600000", Zone: "low", Score: decisionNumber(20), PEPercentile: decisionNumber(20), PBPercentile: decisionNumber(20), SampleSize: 500, TradeDate: now.Format("20060102"), UpdatedAt: now}
	put := func(key string, value any, ttl time.Duration) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.store.PutCache(ctx, key, "test", data, ttl); err != nil {
			t.Fatal(err)
		}
	}
	put("valuation:600000", v, time.Hour)
	generated := now.Add(-time.Hour)
	quality := supportedReview("a")
	quality.Code = "600000"
	put(portfolioAIKey(state), domain.PortfolioAIAnalysis{GeneratedAt: generated, Items: []domain.PortfolioAIItem{quality}}, time.Hour)
	first, found, err := s.LatestPortfolioAIAnalysis(ctx)
	if err != nil || !found {
		t.Fatalf("cache not loaded: %v %v", found, err)
	}
	var firstBudget float64
	for _, item := range first.Items {
		firstBudget += item.ResearchBudget
	}
	if firstBudget <= 0 {
		t.Fatal("valid cache did not produce a bounded candidate")
	}
	// Price-only changes keep the quality cache key, but cannot keep old actions.
	holdings[0].CurrentPrice = decisionNumber(100)
	newState, err := s.store.SavePortfolio(ctx, holdings)
	if err != nil {
		t.Fatal(err)
	}
	if portfolioAIKey(newState) != portfolioAIKey(state) {
		t.Fatal("fixture must reuse the quality cache")
	}
	second, found, err := s.LatestPortfolioAIAnalysis(ctx)
	if err != nil || !found {
		t.Fatalf("new cache read failed: %v", err)
	}
	if second.PortfolioRevision != newState.Revision || !second.GeneratedAt.Equal(generated) || second.DecisionAsOf.Before(now) {
		t.Fatalf("wrong decision/research versions: %#v", second)
	}
	for _, item := range second.Items {
		if item.InvestmentID == "a" && (item.Action != "reduce" || item.ResearchBudget != 0 || item.ReferenceValue != 0 || item.ActualWeight <= 8) {
			t.Fatalf("stale action survived: %#v", item)
		}
	}
	// Expired quality must not authorize adds even with valid prices and valuation.
	put(portfolioAIKey(state), domain.PortfolioAIAnalysis{GeneratedAt: generated, Items: []domain.PortfolioAIItem{quality}}, -time.Minute)
	holdings[0].CurrentPrice = decisionNumber(10)
	if _, err := s.store.SavePortfolio(ctx, holdings); err != nil {
		t.Fatal(err)
	}
	expired, _, err := s.LatestPortfolioAIAnalysis(ctx)
	if err != nil || !expired.Stale {
		t.Fatalf("expired cache not flagged: %v", err)
	}
	for _, item := range expired.Items {
		if item.Action == "add" || item.ResearchBudget != 0 {
			t.Fatal("expired quality authorized spending")
		}
	}
}

func TestGuardIsIdempotentAcrossPerSecurityAndPortfolioPasses(t *testing.T) {
	advice, review := decisionFixture()
	applyPortfolioDecisionGuards(&review, advice)
	first, _ := json.Marshal(review)
	applyPortfolioDecisionGuards(&review, advice)
	second, _ := json.Marshal(review)
	if string(first) != string(second) {
		t.Fatal("reapplying guards changed the decision")
	}
}

func TestPriceRecoveryDoesNotRequireRepeatingQualityReview(t *testing.T) {
	advice, review := decisionFixture()
	advice.Summary.PricesReady = false
	applyPortfolioDecisionGuards(&review, advice)
	if review.Items[0].Confidence != "low" || review.Items[0].EvidenceConfidence != "high" {
		t.Fatal("price confidence must stay separate from quality confidence")
	}
	advice.Summary.PricesReady = true
	applyPortfolioDecisionGuards(&review, advice)
	for _, item := range review.Items {
		if item.Action != "add" || item.ResearchBudget <= 0 {
			t.Fatal("fresh prices did not restore valid research eligibility")
		}
	}
}

func TestReusedHoldingIDCannotTransferQualityToAnotherStock(t *testing.T) {
	advice, review := decisionFixture()
	advice.Items = advice.Items[:1]
	advice.Items[0].Code = "different-security"
	applyPortfolioDecisionGuards(&review, advice)
	if review.Items[0].QualityRating == "A" || review.Items[0].ResearchBudget != 0 {
		t.Fatal("quality was transferred across securities sharing an ID")
	}
}

func TestFreshPortfolioAdviceDoesNotCountExternalFunding(t *testing.T) {
	now := time.Now()
	advice := portfolioanalysis.PortfolioAdvice(domain.PortfolioState{Investments: []domain.PortfolioHolding{
		{ID: "a", Code: "600000", Type: "stock", Industry: "银行", Amount: 200, CurrentPrice: decisionNumber(10), LastUpdate: &now, TargetPercentage: 5},
	}}, nil, nil, now)
	if advice.Summary.CashBalance != 0 || advice.Summary.AvailableCash != 0 {
		t.Fatal("unrecorded funding must not become spending power")
	}
}
