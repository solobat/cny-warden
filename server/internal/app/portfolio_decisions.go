package app

import (
	"math"
	"sort"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

// applyPortfolioDecisionGuards is the only path from quality reviews to
// displayed decisions. Cached actions/amounts are never authoritative.
// Budgets are research ceilings, not executable orders or broker balances.
func applyPortfolioDecisionGuards(review *domain.PortfolioAIAnalysis, advice domain.PortfolioAdvice) {
	byID := map[string]domain.PortfolioAIItem{}
	for _, item := range review.Items {
		byID[item.InvestmentID] = item
	}
	items := make([]domain.PortfolioAIItem, 0, len(advice.Items))
	baseByID := map[string]domain.PortfolioAdviceItem{}
	industryValues, securityValues := map[string]float64{}, map[string]float64{}
	for _, base := range advice.Items {
		baseByID[base.InvestmentID] = base
		industryValues[base.Industry] += base.MarketValue
		if base.AssetType == "stock" {
			securityValues[domain.NormalizeCode(base.Code)] += base.MarketValue
		}
		item, found := byID[base.InvestmentID]
		if !found || domain.NormalizeCode(item.Code) != domain.NormalizeCode(base.Code) {
			item = failedSecurityAIItem(base)
		}
		item.InvestmentID, item.Code, item.Name = base.InvestmentID, base.Code, base.Name
		item.ActualWeight, item.TargetWeight = base.ActualWeight, base.TargetWeight
		item.Industry, item.IndustryWeight = base.Industry, base.IndustryWeight
		item.WeightsReliable = base.WeightsReliable
		item.ValuationZone = "unknown"
		if base.Valuation != nil {
			item.ValuationZone = base.Valuation.Zone
		}
		item.ReferenceValue, item.ResearchBudget = 0, 0
		item.TargetGapValue = base.TargetGapValue
		item.DecisionReasons = append([]string{}, base.BuyBlockedReasons...)
		if item.EvidenceConfidence == "" {
			item.EvidenceConfidence = enumOr(item.Confidence, []string{"low", "medium", "high"}, "low")
		}
		item.Confidence = item.EvidenceConfidence
		item.QualityRating = qualityRating(base.AssetType, item.Dimensions)
		item.ThesisStatus = thesisFromRating(item.QualityRating)
		if base.AssetType != "stock" {
			item.Dimensions = []domain.QualityDimension{}
		}
		item.MissingEvidence = reconcileMissingEvidence(item.MissingEvidence, item.Dimensions)
		requestedExit := item.Action == "exit" && item.ThesisStatus == "broken"
		switch {
		case requestedExit:
			item.Action = "exit"
		case base.Action == "reduce":
			item.Action = "reduce"
			item.DecisionReasons = append(item.DecisionReasons, base.Rationale...)
		case base.AssetType != "stock":
			item.Action = "hold"
		case item.ThesisStatus == "broken":
			item.Action = "pause"
			item.DecisionReasons = append(item.DecisionReasons, "公司质地存在破坏信号，暂停新增并核验原文")
		case item.ValuationZone == "high":
			item.Action = "pause"
		case !base.BuyEligible:
			item.Action = enumOr(base.Action, []string{"hold", "research"}, "research")
		case item.QualityRating != "A" || len(item.MissingEvidence) != 0 || item.Confidence == "low" || review.Stale:
			item.Action = "research"
			item.DecisionReasons = append(item.DecisionReasons, "质地证据未完整通过、置信不足或复核已过期")
		default:
			item.Action = "add"
		}
		if !advice.Summary.PricesReady {
			item.Confidence = "low"
			item.TargetGapValue = nil
		}
		items = append(items, item)
	}
	// Allocate proportionally to eligible target gaps, then scale shared issuer
	// and industry ceilings. Unused cash stays cash; no sale proceeds are assumed.
	sort.Slice(items, func(i, j int) bool { return items[i].InvestmentID < items[j].InvestmentID })
	fee := advice.Methodology.FeeBufferRate
	available := advice.Summary.AvailableCash
	if !advice.Summary.PricesReady || fee < 0 || math.IsNaN(fee) || math.IsInf(fee, 0) || available < 0 || math.IsNaN(available) || math.IsInf(available, 0) {
		available = 0
	}
	remaining := available / (1 + math.Max(0, fee))
	// Use the worst-case fee drag for all post-allocation concentration tests.
	postFeeTotal := advice.Summary.TotalValue - (available - remaining)
	budgets := map[string]float64{}
	totalBudget := 0.0
	for _, item := range items {
		base := baseByID[item.InvestmentID]
		if item.Action != "add" || base.TargetGapValue == nil || postFeeTotal <= 0 {
			continue
		}
		budget := math.Min(*base.TargetGapValue, postFeeTotal*advice.Methodology.SingleStockAddLimit/100-securityValues[domain.NormalizeCode(item.Code)])
		budget = math.Min(budget, postFeeTotal*advice.Methodology.IndustryHardLimit/100-industryValues[item.Industry])
		if budget > 0 && !math.IsNaN(budget) && !math.IsInf(budget, 0) {
			budgets[item.InvestmentID] = budget
			totalBudget += budget
		}
	}
	if totalBudget > remaining {
		for id := range budgets {
			budgets[id] *= remaining / totalBudget
		}
	}
	securityBudgets, industryBudgets := map[string]float64{}, map[string]float64{}
	for _, item := range items {
		securityBudgets[domain.NormalizeCode(item.Code)] += budgets[item.InvestmentID]
		industryBudgets[item.Industry] += budgets[item.InvestmentID]
	}
	for index := range items {
		item := &items[index]
		if item.Action == "add" {
			code := domain.NormalizeCode(item.Code)
			budget := budgets[item.InvestmentID]
			scale := 1.0
			if securityBudgets[code] > 0 {
				scale = math.Min(scale, (postFeeTotal*advice.Methodology.SingleStockAddLimit/100-securityValues[code])/securityBudgets[code])
			}
			if industryBudgets[item.Industry] > 0 {
				scale = math.Min(scale, (postFeeTotal*advice.Methodology.IndustryHardLimit/100-industryValues[item.Industry])/industryBudgets[item.Industry])
			}
			budget = math.Floor(math.Max(0, budget*scale)*100) / 100
			if budget <= 0 || math.IsNaN(budget) || math.IsInf(budget, 0) {
				item.Action = "research"
				item.DecisionReasons = append(item.DecisionReasons, "共享现金预算或加仓后的单股、行业空间不足")
			} else {
				item.ResearchBudget = budget
				item.DecisionReasons = append(item.DecisionReasons, "额度已计入本轮其他候选和费用缓冲；下单前仍需核验可用资金、整手与成交条件")
			}
		}
		item.ActionLabel = aiActionLabel(item.Action)
	}
	sort.SliceStable(items, func(i, j int) bool { return aiActionPriority(items[i].Action) < aiActionPriority(items[j].Action) })
	summary := summarizeSecurityAnalyses(items, advice.PortfolioRevision, review.GeneratedAt, review.Model)
	review.Items, review.Summary = items, summary.Summary
	review.RiskLevel, review.Confidence = summary.RiskLevel, summary.Confidence
	if !advice.Summary.PricesReady && review.RiskLevel == "low" {
		review.RiskLevel = "medium"
	}
	review.PortfolioObservations, review.Disclaimer = summary.PortfolioObservations, summary.Disclaimer
	review.PortfolioRevision, review.DecisionAsOf = advice.PortfolioRevision, advice.GeneratedAt
	if review.DecisionAsOf.IsZero() {
		review.DecisionAsOf = time.Now()
	}
}
