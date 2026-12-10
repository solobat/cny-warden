package app

import (
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestNormalizeAIOutputKeepsBackendAmountsAndDowngradesUnsafeAdd(t *testing.T) {
	advice := domain.PortfolioAdvice{
		Summary:     domain.PortfolioAdviceSummary{PricesReady: true},
		Methodology: domain.PortfolioAdviceMethodology{IndustryHardLimit: 25},
		Items: []domain.PortfolioAdviceItem{{
			InvestmentID:             "holding-1",
			AssetType:                "stock",
			Code:                     "600000",
			Name:                     "测试股票",
			Industry:                 "银行",
			ActualWeight:             2,
			TargetWeight:             5,
			IndustryWeight:           12,
			ReferenceAdjustmentValue: 30000,
			Valuation:                &domain.ValuationAssessment{Zone: "low"},
		}},
	}
	payload := []byte(`{
		"riskLevel":"medium",
		"confidence":"medium",
		"summary":"低估不等于可以直接买入。",
		"portfolioObservations":["行业尚未超限"],
		"limitations":["治理证据不足"],
		"items":[{
			"investmentId":"holding-1",
			"action":"add",
			"thesisStatus":"supported",
			"confidence":"medium",
			"rationale":["估值与仓位通过筛查"],
			"missingEvidence":["大股东资本配置"],
			"reviewTrigger":"补齐治理证据"
		}]
	}`)
	result, err := normalizeAIOutput(payload, advice, "deepseek-test", 3, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("unexpected items: %#v", result.Items)
	}
	item := result.Items[0]
	if item.Action != "research" || item.ActionLabel != "研究候选" {
		t.Fatalf("unsafe add should be downgraded: %#v", item)
	}
	if item.ReferenceValue != 0 || item.ResearchBudget != 0 {
		t.Fatalf("legacy target gap must not become a trading amount: %#v", item)
	}
}

func TestNormalizeAIOutputRejectsMissingSummary(t *testing.T) {
	_, err := normalizeAIOutput([]byte(`{"items":[]}`), domain.PortfolioAdvice{}, "model", 1, time.Now())
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestNormalizeAIOutputCannotWeakenHighValuationGuard(t *testing.T) {
	advice := domain.PortfolioAdvice{
		Items: []domain.PortfolioAdviceItem{{
			InvestmentID: "holding-1",
			AssetType:    "stock",
			Action:       "watch",
			Valuation:    &domain.ValuationAssessment{Zone: "high"},
		}},
	}
	payload := []byte(`{
		"summary":"高估标的不追价。",
		"items":[{
			"investmentId":"holding-1",
			"action":"research",
			"thesisStatus":"uncertain",
			"confidence":"medium"
		}]
	}`)
	result, err := normalizeAIOutput(payload, advice, "model", 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if result.Items[0].Action != "pause" || result.Items[0].ActionLabel != "暂停加仓" {
		t.Fatalf("high valuation guard was weakened: %#v", result.Items[0])
	}
}

func TestPortfolioFingerprintIgnoresPricesButTracksPositionChanges(t *testing.T) {
	priceA := 10.0
	priceB := 11.0
	base := []domain.PortfolioHolding{{
		ID: "holding-1", Code: "600000", Type: "stock", Amount: 100,
		TargetPercentage: 5, Industry: "银行", CurrentPrice: &priceA,
	}}
	priceChanged := append([]domain.PortfolioHolding(nil), base...)
	priceChanged[0].CurrentPrice = &priceB
	if portfolioFingerprint(base) != portfolioFingerprint(priceChanged) {
		t.Fatal("price-only refresh must reuse the AI analysis cache")
	}
	positionChanged := append([]domain.PortfolioHolding(nil), base...)
	positionChanged[0].Amount = 200
	if portfolioFingerprint(base) == portfolioFingerprint(positionChanged) {
		t.Fatal("position changes must invalidate the AI analysis cache")
	}
}

func TestValidatedQualityDimensionsRequiresTwoKnownSources(t *testing.T) {
	evidence := aiEvidence{Sources: []aiEvidenceSource{
		{ID: "metric:1", Type: "financial_metric", Title: "指标 1"},
		{ID: "report:1", Type: "periodic_report", Title: "年报", URL: "https://example.test/report.pdf", Excerpt: "[PAGE 8]\n原文"},
	}}
	dimensions := validatedQualityDimensions([]aiModelDimension{
		{Key: "competitive_position", Status: "supported", Summary: "有证据", Evidence: []aiModelEvidence{
			{SourceID: "metric:1", Fact: "盈利能力稳定", Direction: "positive"},
			{SourceID: "report:1", Fact: "市场地位稳定", Direction: "positive", Page: 8},
		}},
		{Key: "growth_engine", Status: "supported", Summary: "来源不足", Evidence: []aiModelEvidence{
			{SourceID: "invented", Fact: "模型编造来源", Direction: "positive"},
		}},
	}, evidence)
	if dimensions[0].Status != "supported" || len(dimensions[0].Evidence) != 2 {
		t.Fatalf("known multi-source evidence should pass: %#v", dimensions[0])
	}
	if dimensions[1].Status != "uncertain" || len(dimensions[1].Evidence) != 0 {
		t.Fatalf("unknown source must be rejected: %#v", dimensions[1])
	}
	if dimensions[0].Evidence[1].Page != 8 {
		t.Fatalf("verified report page should be preserved: %#v", dimensions[0].Evidence[1])
	}
}

func TestQualityRatingIsBackendComputed(t *testing.T) {
	dimensions := defaultQualityDimensions("stock")
	for index := range dimensions {
		dimensions[index].Status = "supported"
	}
	if rating := qualityRating("stock", dimensions); rating != "A" {
		t.Fatalf("expected A, got %s", rating)
	}
	dimensions[1].Status = "broken"
	if rating := qualityRating("stock", dimensions); rating != "D" {
		t.Fatalf("broken thesis must be D, got %s", rating)
	}
	if rating := qualityRating("etf", dimensions); rating != "N" {
		t.Fatalf("non-stock must be N, got %s", rating)
	}
}

func TestReconcileMissingEvidenceUsesValidatedDimensionProgress(t *testing.T) {
	dimensions := []domain.QualityDimension{
		{Key: "competitive_position", Label: "竞争地位", Status: "uncertain", Evidence: []domain.QualityEvidence{{SourceID: "report:1"}}},
		{Key: "growth_engine", Label: "增长来源", Status: "supported", Evidence: []domain.QualityEvidence{{SourceID: "report:1"}, {SourceID: "metric:1"}}},
		{Key: "shareholder_quality", Label: "股东与资本配置", Status: "uncertain"},
	}
	missing := reconcileMissingEvidence([]string{
		"竞争地位与护城河的具体证据", "未来增长来源的可信预测", "大股东和资本配置质量证据",
	}, dimensions)
	if len(missing) != 2 {
		t.Fatalf("expected only unresolved dimensions, got %#v", missing)
	}
	if missing[0] != "竞争地位：已有财务与主营构成线索，仍缺市场份额、品牌份额或行业排名等独立证据" {
		t.Fatalf("expected evidence progress, got %#v", missing)
	}
	if missing[1] != "股东与资本配置：缺少分红、回购、并购或关联交易的连续记录" {
		t.Fatalf("expected actionable shareholder gap, got %#v", missing)
	}
}

func TestLatestFullAnnualReportPrefersChineseEdition(t *testing.T) {
	reports := []domain.CompanyReport{
		{Title: "2025年年度报告（英文版）", ReportType: "annual"},
		{Title: "2025年年度报告", ReportType: "annual"},
		{Title: "2025年年度报告摘要", ReportType: "annual", IsSummary: true},
	}
	if index := latestFullAnnualReportIndex(reports); index != 1 {
		t.Fatalf("expected Chinese full annual report at index 1, got %d", index)
	}
}

func TestSecurityAIKeyTracksEvidenceVersion(t *testing.T) {
	item := domain.PortfolioAdviceItem{InvestmentID: "holding-1", Code: "000538", Name: "云南白药"}
	first := aiEvidence{Sources: []aiEvidenceSource{{ID: "report:1", Type: "periodic_report", Excerpt: "[PAGE 1] 旧年报"}}}
	second := aiEvidence{Sources: []aiEvidenceSource{{ID: "report:2", Type: "periodic_report", Excerpt: "[PAGE 1] 新年报"}}}
	if securityAIKey(item, first) == securityAIKey(item, second) {
		t.Fatal("a new report/evidence version must invalidate the per-security analysis")
	}
}

func TestSummarizeSecurityAnalysesReportsVerificationProgress(t *testing.T) {
	items := []domain.PortfolioAIItem{
		{QualityRating: "A", Action: "add", Confidence: "high"},
		{QualityRating: "C", Action: "research", Confidence: "medium"},
		{QualityRating: "D", Action: "reduce", Confidence: "low"},
	}
	analysis := summarizeSecurityAnalyses(items, 3, time.Now(), "deepseek-test")
	if analysis.RiskLevel != "high" || analysis.Confidence != "low" {
		t.Fatalf("unexpected portfolio summary: %#v", analysis)
	}
	if analysis.Summary == "" || len(analysis.PortfolioObservations) == 0 {
		t.Fatalf("verification progress must be visible: %#v", analysis)
	}
}

func TestValidatedQualityDimensionsIncludesVerifiedStructuredFactsWithoutUpgradingStatus(t *testing.T) {
	evidence := aiEvidence{Sources: []aiEvidenceSource{
		{
			ID: "quality:mainbz:600519:20251231", Type: "business_composition", Title: "主营构成", Date: "20251231",
			Data: map[string]any{"period": "20251231", "items": []map[string]any{{"bz_item": "茅台酒"}, {"bz_item": "系列酒"}}},
		},
		{
			ID: "quality:dividend:600519:20251231:0", Type: "dividend", Title: "分红", Date: "20260622",
			Data: map[string]any{"end_date": "20251231", "div_proc": "实施", "cash_div_tax": 28.02423},
		},
		{
			ID: "quality:pledge:600519:20260731", Type: "pledge", Title: "质押", Date: "20260731",
			Data: map[string]any{"end_date": "20260731", "pledge_ratio": 0.04, "pledge_count": 7},
		},
	}}
	dimensions := validatedQualityDimensions([]aiModelDimension{
		{Key: "competitive_position", Status: "uncertain", Summary: "仍需判断"},
		{Key: "growth_engine", Status: "uncertain", Summary: "仍需判断"},
		{Key: "shareholder_quality", Status: "uncertain", Summary: "仍需判断"},
	}, evidence)
	if dimensions[0].Status != "uncertain" || len(dimensions[0].Evidence) != 1 || dimensions[0].Evidence[0].SourceType != "business_composition" {
		t.Fatalf("business facts should be visible without changing status: %#v", dimensions[0])
	}
	if dimensions[1].Status != "uncertain" || len(dimensions[1].Evidence) != 1 {
		t.Fatalf("growth should receive the business composition fact: %#v", dimensions[1])
	}
	if dimensions[2].Status != "uncertain" || len(dimensions[2].Evidence) != 2 {
		t.Fatalf("governance facts should be visible without changing status: %#v", dimensions[2])
	}
	if dimensions[2].Evidence[0].Direction != "neutral" || dimensions[2].Evidence[1].Direction != "neutral" {
		t.Fatalf("deterministic facts must not imply a quality direction: %#v", dimensions[2])
	}
}
