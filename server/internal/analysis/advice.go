package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

const (
	lowValuationCutoff   = 30.0
	highValuationCutoff  = 70.0
	minimumTolerance     = 1.0
	maximumTolerance     = 3.0
	targetToleranceRatio = 0.35
	industrySoftLimit    = 20.0
	industryHardLimit    = 25.0
)

// PortfolioAdvice combines the user's target allocation with relative
// valuation. It deliberately keeps valuation and position risk separate so a
// missing valuation never becomes a false buy signal.
func PortfolioAdvice(state domain.PortfolioState, valuations map[string]domain.ValuationAssessment, valuationErrors []domain.QuoteError, now time.Time) domain.PortfolioAdvice {
	result := domain.PortfolioAdvice{
		GeneratedAt:       now,
		PortfolioRevision: state.Revision,
		Items:             make([]domain.PortfolioAdviceItem, 0, len(state.Investments)),
		Warnings:          []string{},
		Methodology: domain.PortfolioAdviceMethodology{
			Version:                 "shengjing-combination-v1",
			LowValuationCutoff:      lowValuationCutoff,
			HighValuationCutoff:     highValuationCutoff,
			MinimumTolerance:        minimumTolerance,
			MaximumTolerance:        maximumTolerance,
			TargetToleranceRatio:    targetToleranceRatio,
			ValuationWindow:         "近三年 PE/PB 历史分位",
			SkillName:               "apply-shengjing-portfolio-method",
			RebalanceWindow:         "半年到一年，硬风险与逻辑破坏除外",
			IndustrySoftLimit:       industrySoftLimit,
			IndustryHardLimit:       industryHardLimit,
			FundamentalGateRequired: true,
		},
	}

	values := make(map[string]float64, len(state.Investments))
	priced := make(map[string]bool, len(state.Investments))
	industryValues := make(map[string]float64)
	stockCount := 0
	valuedStockCount := 0
	for _, holding := range state.Investments {
		price, ok := holdingPrice(holding)
		if ok {
			values[holding.ID] = price * holding.Amount
			priced[holding.ID] = true
			result.Summary.TotalValue += values[holding.ID]
			industryValues[industryFor(holding)] += values[holding.ID]
		}
		result.Summary.TargetWeightTotal += holding.TargetPercentage
		if holding.Type == "stock" {
			stockCount++
			if valuation, found := valuations[domain.NormalizeCode(holding.Code)]; found && valuation.Score != nil {
				valuedStockCount++
			}
		}
	}
	if stockCount > 0 {
		result.Summary.ValuationCoverage = float64(valuedStockCount) / float64(stockCount) * 100
	}
	if result.Summary.TotalValue <= 0 && len(state.Investments) > 0 {
		result.Warnings = append(result.Warnings, "当前没有可用价格，暂时无法计算持仓权重。")
	}
	if result.Summary.TargetWeightTotal > 0 && math.Abs(result.Summary.TargetWeightTotal-100) > 1 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("目标仓位合计 %.1f%%，与 100%% 相差较大，调仓金额仅作比例参考。", result.Summary.TargetWeightTotal))
	}
	if len(valuationErrors) > 0 {
		codes := make([]string, 0, len(valuationErrors))
		for _, item := range valuationErrors {
			codes = append(codes, item.Code)
		}
		result.Warnings = append(result.Warnings, fmt.Sprintf("%d 只股票未取得估值（%s），这些标的只按仓位分析。", len(codes), strings.Join(codes, "、")))
	}
	industryWeights := make(map[string]float64, len(industryValues))
	for industry, value := range industryValues {
		if result.Summary.TotalValue > 0 {
			industryWeights[industry] = value / result.Summary.TotalValue * 100
		}
		if industryWeights[industry] > industrySoftLimit {
			result.Summary.ConcentratedIndustryCount++
		}
	}

	for _, holding := range state.Investments {
		item := analyzeHolding(holding, values[holding.ID], priced[holding.ID], result.Summary.TotalValue, industryWeights[industryFor(holding)], valuations)
		result.Items = append(result.Items, item)
		switch item.Action {
		case "add":
			result.Summary.AddCount++
		case "research":
			result.Summary.ResearchCount++
		case "reduce":
			result.Summary.ReduceCount++
		case "hold":
			result.Summary.HoldCount++
		case "set_target":
			result.Summary.NeedsDataCount++
		default:
			result.Summary.WatchCount++
		}
		if item.PositionState == "unpriced" {
			result.Summary.NeedsDataCount++
		}
	}

	sort.SliceStable(result.Items, func(i, j int) bool {
		if result.Items[i].Priority != result.Items[j].Priority {
			return result.Items[i].Priority < result.Items[j].Priority
		}
		if math.Abs(result.Items[i].WeightDrift) != math.Abs(result.Items[j].WeightDrift) {
			return math.Abs(result.Items[i].WeightDrift) > math.Abs(result.Items[j].WeightDrift)
		}
		return result.Items[i].MarketValue > result.Items[j].MarketValue
	})
	return result
}

func analyzeHolding(holding domain.PortfolioHolding, marketValue float64, hasPrice bool, totalValue, industryWeight float64, valuations map[string]domain.ValuationAssessment) domain.PortfolioAdviceItem {
	item := domain.PortfolioAdviceItem{
		InvestmentID:      holding.ID,
		Code:              holding.Code,
		Name:              holding.Name,
		AssetType:         holding.Type,
		Industry:          industryFor(holding),
		MarketValue:       marketValue,
		IndustryWeight:    industryWeight,
		TargetWeight:      holding.TargetPercentage,
		Action:            "watch",
		ActionLabel:       "观察",
		Urgency:           "low",
		Confidence:        "low",
		FundamentalStatus: "unverified",
		Priority:          4,
		Rationale:         []string{},
		EvidenceGaps:      []string{},
	}
	if holding.Type != "stock" {
		item.FundamentalStatus = "not_applicable"
		item.EvidenceGaps = append(item.EvidenceGaps, "基金或指数策略的长期有效性与跟踪质量")
	}
	if totalValue > 0 {
		item.ActualWeight = marketValue / totalValue * 100
	}
	if holding.TargetPercentage > 0 {
		item.WeightDrift = item.ActualWeight - holding.TargetPercentage
		item.Tolerance = toleranceFor(holding.TargetPercentage)
	}
	if valuation, found := valuations[domain.NormalizeCode(holding.Code)]; found {
		copy := valuation
		item.Valuation = &copy
	}

	if !hasPrice {
		item.PositionState = "unpriced"
		item.ActionLabel = "补充行情"
		item.Urgency = "data"
		item.Rationale = append(item.Rationale, "当前价格缺失，市值和持仓占比不可靠。")
		return item
	}
	if holding.TargetPercentage <= 0 {
		item.PositionState = "unset"
		item.Action = "set_target"
		item.ActionLabel = "设置目标仓位"
		item.Urgency = "data"
		item.Priority = 3
		item.Rationale = append(item.Rationale, fmt.Sprintf("当前占比 %.1f%%，但尚未设置目标仓位。", item.ActualWeight))
		return item
	}

	switch {
	case item.WeightDrift > item.Tolerance:
		item.PositionState = "overweight"
	case item.WeightDrift < -item.Tolerance:
		item.PositionState = "underweight"
	default:
		item.PositionState = "balanced"
	}
	item.Rationale = append(item.Rationale, fmt.Sprintf("实际 %.1f%%，目标 %.1f%%，偏离 %+.1f 个百分点（容忍带 ±%.1f）。", item.ActualWeight, item.TargetWeight, item.WeightDrift, item.Tolerance))
	if item.IndustryWeight > industrySoftLimit {
		item.Rationale = append(item.Rationale, fmt.Sprintf("%s合计占组合 %.1f%%，超过 %.0f%% 的行业软上限。", item.Industry, item.IndustryWeight, industrySoftLimit))
	}

	zone := "unknown"
	if item.Valuation != nil {
		zone = item.Valuation.Zone
		if item.Valuation.Score != nil {
			item.Rationale = append(item.Rationale, fmt.Sprintf("当前 PE/PB 综合历史分位 %.1f%%，处于%s。", *item.Valuation.Score, valuationZoneText(zone)))
		}
		if item.Valuation.Warning != "" {
			item.Rationale = append(item.Rationale, item.Valuation.Warning)
		}
	}

	hardSingleLimit := math.Max(10, item.TargetWeight*2)
	hardConcentration := item.ActualWeight > hardSingleLimit || item.IndustryWeight > industryHardLimit
	switch item.PositionState {
	case "overweight":
		if zone == "high" {
			setAction(&item, "reduce", "分批减仓", "high", 0)
			item.Rationale = append(item.Rationale, "高估与超配同时出现，优先降低集中度。")
		} else if hardConcentration {
			setAction(&item, "reduce", "控制仓位", "high", 0)
			item.Rationale = append(item.Rationale, "单一标的或行业触及硬集中度限制，估值不能抵消组合风险。")
		} else if zone == "low" {
			setAction(&item, "hold", "暂停加仓", "medium", 2)
			item.Rationale = append(item.Rationale, "估值偏低但仓位已经超出目标，暂不继续增加风险敞口。")
		} else {
			setAction(&item, "reduce", "列入再平衡", "medium", 1)
			item.Rationale = append(item.Rationale, "仓位超出低频容忍带，列入下一次半年到一年再平衡，而非立即频繁交易。")
		}
	case "underweight":
		if item.IndustryWeight > industryHardLimit {
			setAction(&item, "hold", "行业超限不加", "high", 1)
			item.Rationale = append(item.Rationale, "标的虽低配，但所属行业已经触及硬上限，不能继续增加相关风险。")
		} else if zone == "low" {
			setAction(&item, "research", "复核后分批加仓", "medium", 1)
			item.Rationale = append(item.Rationale, "低估与低配同时出现，但公司质地证据尚未结构化验证，先进入补仓研究清单。")
		} else if zone == "high" {
			setAction(&item, "watch", "等待回落", "medium", 2)
			item.Rationale = append(item.Rationale, "虽然低于目标，但估值处于历史高位，不建议为追平目标而追价。")
		} else if zone == "fair" {
			setAction(&item, "research", "研究补仓", "low", 2)
			item.Rationale = append(item.Rationale, "估值合理且仓位偏低，但仍需确认竞争力、成长性和股东质量后再执行。")
		} else {
			setAction(&item, "watch", "等待证据", "low", 3)
			item.Rationale = append(item.Rationale, "仓位偏低但估值和质地证据不足，不把缺失数据解释成买入机会。")
		}
	default:
		if zone == "high" {
			setAction(&item, "hold", "持有不追", "low", 2)
			item.Rationale = append(item.Rationale, "仓位仍在目标范围内，但估值偏高，避免新增追价。")
		} else if zone == "low" {
			setAction(&item, "hold", "持有观察", "low", 2)
			item.Rationale = append(item.Rationale, "估值偏低且仓位均衡，可持有并等待新的仓位偏差信号。")
		} else {
			setAction(&item, "hold", "维持仓位", "low", 3)
			item.Rationale = append(item.Rationale, "仓位处于目标容忍带内，当前无需操作。")
		}
	}

	if item.Action == "add" || item.Action == "reduce" || item.Action == "research" {
		item.ReferenceAdjustmentValue = totalValue*item.TargetWeight/100 - item.MarketValue
		if price, ok := holdingPrice(holding); ok {
			item.ReferenceAdjustmentQuantity = roundQuantity(item.ReferenceAdjustmentValue/price, holding.Type)
		}
	}
	item.Confidence = confidenceFor(holding, item.Valuation, item.FundamentalStatus)
	return item
}

func setAction(item *domain.PortfolioAdviceItem, action, label, urgency string, priority int) {
	item.Action = action
	item.ActionLabel = label
	item.Urgency = urgency
	item.Priority = priority
}

func holdingPrice(holding domain.PortfolioHolding) (float64, bool) {
	if holding.Type == "cash" {
		return 1, true
	}
	if holding.CurrentPrice == nil || *holding.CurrentPrice <= 0 || holding.Amount < 0 {
		return 0, false
	}
	return *holding.CurrentPrice, true
}

func toleranceFor(target float64) float64 {
	value := math.Max(minimumTolerance, math.Min(maximumTolerance, target*targetToleranceRatio))
	return math.Round(value*10) / 10
}

func roundQuantity(quantity float64, _ string) float64 {
	return math.Round(quantity)
}

func confidenceFor(holding domain.PortfolioHolding, valuation *domain.ValuationAssessment, fundamentalStatus string) string {
	if holding.PriceStale {
		return "low"
	}
	if valuation == nil || valuation.Score == nil {
		return "medium"
	}
	if valuation.SampleSize >= 500 && valuation.Warning == "" && fundamentalStatus == "supported" {
		return "high"
	}
	if valuation.SampleSize >= 120 {
		return "medium"
	}
	return "low"
}

func industryFor(holding domain.PortfolioHolding) string {
	if value := strings.TrimSpace(holding.Industry); value != "" {
		return value
	}
	if value := strings.TrimSpace(holding.Sector); value != "" {
		return value
	}
	switch holding.Type {
	case "stock":
		return "未分类股票"
	case "etf":
		return "ETF"
	case "fund":
		return "基金"
	default:
		return holding.Type
	}
}

func valuationZoneText(zone string) string {
	switch zone {
	case "low":
		return "历史低估区"
	case "high":
		return "历史高估区"
	case "fair":
		return "合理区间"
	default:
		return "样本不足区"
	}
}
