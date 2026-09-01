package app

import (
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestNormalizeMarketBatchValidatesEveryInput(t *testing.T) {
	now := time.Date(2026, 8, 6, 2, 30, 0, 0, time.Local)
	input := []domain.MarketStock{
		{Code: "000001", Financials: []domain.FinancialMetrics{{ReportDate: "20260331"}}},
		{Code: "600000"},
	}
	content := []byte(`{"items":[{"code":"000001","grade":"b级","confidence":"medium","shengjingStatus":"supported","zhangStatus":"positive","valuationZone":"low","summary":"财务指标较稳","positiveSignals":["ROE稳定"],"riskSignals":[],"missingEvidence":["治理证据"],"reviewTrigger":"核验年报"}]}`)
	items, err := normalizeMarketBatch(content, input, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected every input stock, got %d", len(items))
	}
	if items[0].Grade != "B" || items[0].ShengjingStatus != "uncertain" || items[0].ShengjingStage != "research_candidate" || items[0].FinancialPeriod != "20260331" {
		t.Fatalf("screen must not claim supported thesis: %#v", items[0])
	}
	if items[1].Grade != "N" || items[1].Confidence != "low" {
		t.Fatalf("missing model item must become N: %#v", items[1])
	}
}

func TestNextMarketScanUsesTuesdayAndFriday(t *testing.T) {
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.Local) // Thursday
	next := nextMarketScan(now, 2, 30)
	if next.Weekday() != time.Friday || next.Hour() != 2 || next.Minute() != 30 {
		t.Fatalf("unexpected next scan: %s", next)
	}
}

func TestMarketScanSlotIsNotSuppressedByPreviousManualRun(t *testing.T) {
	slot := time.Date(2026, 8, 7, 2, 30, 0, 0, time.Local)
	manualRun := time.Date(2026, 8, 6, 3, 40, 0, 0, time.Local)
	if marketScanSlotCompleted(manualRun, slot) {
		t.Fatal("a Thursday manual run must not suppress the Friday slot")
	}
	completed := time.Date(2026, 8, 7, 3, 40, 0, 0, time.Local)
	if !marketScanSlotCompleted(completed, slot) {
		t.Fatal("a run completed after the scheduled slot should count as handled")
	}
}

func TestClassifyStateCapitalUsesControllerEvidence(t *testing.T) {
	tests := []struct {
		controller, controllerType, wantType, wantLabel string
	}{
		{"国务院国有资产监督管理委员会", "中央国企", "central", "国务院国资委"},
		{"中国移动通信集团有限公司", "中央国企", "central", "中央国资"},
		{"贵州省人民政府国有资产监督管理委员会", "地方国企", "local", "地方国资委"},
		{"徐州工程机械集团有限公司", "地方国企", "local", "地方国资"},
		{"某国有资本投资公司", "国有企业", "other", "国资背景"},
		{"张三", "自然人", "", ""},
	}
	for _, test := range tests {
		gotType, gotLabel := classifyStateCapital(test.controller, test.controllerType)
		if gotType != test.wantType || gotLabel != test.wantLabel {
			t.Fatalf("classify %q/%q = %q/%q, want %q/%q", test.controller, test.controllerType, gotType, gotLabel, test.wantType, test.wantLabel)
		}
	}
}

func TestMatchesStateCapitalFilter(t *testing.T) {
	if !matchesStateCapital("central", "state") || !matchesStateCapital("local", "local") || matchesStateCapital("", "state") || matchesStateCapital("central", "non_state") {
		t.Fatal("state-capital filter must distinguish central, local and non-state stocks")
	}
}

func TestMarketShengjingStageSeparatesDecisionStates(t *testing.T) {
	tests := []struct {
		rating domain.MarketQualityRating
		want   string
	}{
		{domain.MarketQualityRating{Grade: "B", ShengjingStatus: "uncertain", ZhangStatus: "positive", ValuationZone: "low"}, "research_candidate"},
		{domain.MarketQualityRating{Grade: "C", ShengjingStatus: "uncertain", ZhangStatus: "neutral", ValuationZone: "fair"}, "evidence_review"},
		{domain.MarketQualityRating{Grade: "C", ShengjingStatus: "uncertain", ZhangStatus: "negative", ValuationZone: "low"}, "risk_review"},
		{domain.MarketQualityRating{Grade: "D", ShengjingStatus: "broken", ZhangStatus: "negative", ValuationZone: "high"}, "broken"},
		{domain.MarketQualityRating{Grade: "N", ShengjingStatus: "uncertain", ZhangStatus: "uncertain", ValuationZone: "unknown"}, "insufficient"},
	}
	for _, test := range tests {
		applyMarketShengjingStage(&test.rating)
		if test.rating.ShengjingStage != test.want || test.rating.ShengjingReason == "" {
			t.Fatalf("stage=%q reason=%q, want %q", test.rating.ShengjingStage, test.rating.ShengjingReason, test.want)
		}
	}
}

func TestNormalizeMarketBatchDerivesUsefulFallbackGrade(t *testing.T) {
	input := []domain.MarketStock{{Code: "000333", Industry: "家用电器", Financials: []domain.FinancialMetrics{{ReportDate: "20260331"}}}}
	content := []byte(`{"items":[{"code":"000333","grade":"N","confidence":"medium","shengjingStatus":"uncertain","zhangStatus":"positive","valuationZone":"fair","summary":"财务质量较稳","positiveSignals":[],"riskSignals":[],"missingEvidence":["治理证据"],"reviewTrigger":"核验年报"}]}`)
	items, err := normalizeMarketBatch(content, input, nil, time.Now())
	if err != nil || len(items) != 1 || items[0].Grade != "B" {
		t.Fatalf("expected deterministic B fallback, items=%#v err=%v", items, err)
	}
}

func TestNormalizeMarketBatchCapsSpecializedFinancialCompany(t *testing.T) {
	input := []domain.MarketStock{{Code: "000001", Industry: "银行", Financials: []domain.FinancialMetrics{{ReportDate: "20260331"}}}}
	content := []byte(`{"items":[{"code":"000001","grade":"B","confidence":"medium","shengjingStatus":"uncertain","zhangStatus":"positive","valuationZone":"low","summary":"低估值","positiveSignals":[],"riskSignals":[],"missingEvidence":[],"reviewTrigger":"核验银行指标"}]}`)
	items, err := normalizeMarketBatch(content, input, nil, time.Now())
	if err != nil || len(items) != 1 || items[0].Grade != "C" || items[0].ZhangStatus != "uncertain" || items[0].Confidence != "low" || items[0].MissingEvidence[0] != "缺少资本充足率、不良率等行业专用指标" {
		t.Fatalf("financial companies need industry metrics: items=%#v err=%v", items, err)
	}
}

func TestNormalizeMarketBatchValidatesContextEvidenceAndCapsCriticalEvent(t *testing.T) {
	now := time.Date(2026, 8, 6, 3, 0, 0, 0, time.Local)
	input := []domain.MarketStock{{Code: "000333", Industry: "家用电器", Financials: []domain.FinancialMetrics{{ReportDate: "20260331"}}}}
	evidence := []domain.MarketEvidence{
		{ID: "notice:1", Type: "announcement", Code: "000333", Date: "20260805", Title: "关于收到立案调查通知书的公告", Source: "东方财富公告"},
		{ID: "macro:1", Type: "macro", Date: "20260805", Title: "沪深300趋势", Source: "Tushare"},
	}
	content := []byte(`{"items":[{"code":"000333","grade":"B","confidence":"medium","shengjingStatus":"uncertain","zhangStatus":"positive","eventStatus":"negative","macroStatus":"adverse","valuationZone":"fair","summary":"需核验重大事件","positiveSignals":[],"riskSignals":[],"missingEvidence":[],"contextEvidence":[{"id":"notice:1","impact":"negative","reason":"监管事件"},{"id":"invented","impact":"negative","reason":"伪造"}],"reviewTrigger":"核验公告原文"}]}`)
	items, err := normalizeMarketBatch(content, input, evidence, now)
	if err != nil || len(items) != 1 {
		t.Fatalf("unexpected normalization: items=%#v err=%v", items, err)
	}
	if items[0].Grade != "C" || items[0].Confidence != "low" || len(items[0].ContextEvidence) != 1 || items[0].ContextEvidence[0].ID != "notice:1" {
		t.Fatalf("critical event must cap grade and reject invented evidence: %#v", items[0])
	}
}
