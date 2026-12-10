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
	singleStockAddLimit  = 5.0
	singleStockHardLimit = 8.0
	cashReserveWeight    = 15.0
	feeBufferRate        = 0.003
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
			Version:                 "stock-cash-guard-v2",
			SingleStockAddLimit:     singleStockAddLimit,
			SingleStockHardLimit:    singleStockHardLimit,
			CashReserveWeight:       cashReserveWeight,
			FeeBufferRate:           feeBufferRate,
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
	pricesComplete, pricesFresh := true, true
	cashTarget := 0.0
	seen := map[string]bool{}
	securityValues := map[string]float64{}
	for _, holding := range state.Investments {
		price, ok := holdingPrice(holding)
		if seen[holding.ID] || holding.ID == "" || !finite(holding.Amount) || holding.Amount < 0 || !finite(holding.TargetPercentage) || holding.TargetPercentage < 0 || holding.TargetPercentage > 100 {
			pricesComplete = false
		}
		seen[holding.ID] = true
		if holding.Amount != 0 && !ok {
			pricesComplete = false
		}
		if holding.Amount != 0 && !priceFresh(holding, now) {
			pricesFresh = false
		}
		if ok {
			values[holding.ID] = price * holding.Amount
			priced[holding.ID] = true
			result.Summary.TotalValue += values[holding.ID]
			industryValues[industryFor(holding)] += values[holding.ID]
			if holding.Type == "stock" {
				securityValues[domain.NormalizeCode(holding.Code)] += values[holding.ID]
			}
			if holding.Type == "cash" {
				result.Summary.CashBalance += values[holding.ID]
				cashTarget += holding.TargetPercentage
			}
		}
		result.Summary.TargetWeightTotal += holding.TargetPercentage
		if holding.Type == "stock" {
			stockCount++
			if valuation, found := valuations[domain.NormalizeCode(holding.Code)]; found && valuation.Score != nil {
				valuedStockCount++
			}
		}
	}
	result.Summary.PricesReady = pricesComplete && pricesFresh && result.Summary.TotalValue > 0
	result.Summary.CashReserve = result.Summary.TotalValue * math.Max(cashReserveWeight, cashTarget) / 100
	if result.Summary.PricesReady {
		result.Summary.AvailableCash = math.Max(0, result.Summary.CashBalance-result.Summary.CashReserve)
	}
	result.Warnings = append(result.Warnings, "仅新增股票；存量基金不生成加仓额度。现金仅取账本现金资产，账户外资金和预计卖出款不计入。", "研究额度共用现金预算，保留至少 15% 现金并预留 0.3% 费用缓冲；尚未核验冻结资金、交易单位和成交条件，不是下单指令。")
	if !pricesComplete {
		result.Warnings = append(result.Warnings, "存在缺价、无效数值或重复持仓标识，组合分母不完整：暂停仓位指令与金额计算。")
	} else if !pricesFresh {
		result.Warnings = append(result.Warnings, "行情过期或日期未核验：仅展示历史仓位风险，暂停金额计算。行情需无过期标记且更新不超过 72 小时；长假需重新核验。")
	}
	if stockCount > 0 {
		result.Summary.ValuationCoverage = float64(valuedStockCount) / float64(stockCount) * 100
	}
	if result.Summary.TotalValue <= 0 && len(state.Investments) > 0 {
		result.Warnings = append(result.Warnings, "当前没有可用价格，暂时无法计算持仓权重。")
	}
	if result.Summary.TargetWeightTotal > 0 && math.Abs(result.Summary.TargetWeightTotal-100) > 1 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("目标仓位合计 %.1f%%，与 100%% 相差较大，请复核目标口径；目标差额不等于交易金额。", result.Summary.TargetWeightTotal))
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
		securityWeight := 0.0
		if result.Summary.TotalValue > 0 {
			securityWeight = securityValues[domain.NormalizeCode(holding.Code)] / result.Summary.TotalValue * 100
		}
		item := analyzeHolding(holding, values[holding.ID], priced[holding.ID], result.Summary.TotalValue, industryWeights[industryFor(holding)], securityWeight, valuations)
		applyDataAndBuyGuards(&item, holding, result.Summary, pricesComplete, now)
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

func analyzeHolding(holding domain.PortfolioHolding, marketValue float64, hasPrice bool, totalValue, industryWeight, securityWeight float64, valuations map[string]domain.ValuationAssessment) domain.PortfolioAdviceItem {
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
	if holding.Type == "cash" {
		item.PositionState = "balanced"
		setAction(&item, "hold", "保留待投资金", "low", 3)
		item.Rationale = append(item.Rationale, "现金用于保留资金和后续股票研究额度，不作为证券补仓对象。")
		return item
	}
	if holding.Type == "stock" && securityWeight > singleStockHardLimit {
		item.PositionState = "overweight"
		setAction(&item, "reduce", "复核集中风险", "high", 0)
		item.Rationale = append(item.Rationale, fmt.Sprintf("同一股票合计占比 %.1f%%，超过固定 %.0f%% 上限；目标仓位不能放宽此限制。", securityWeight, singleStockHardLimit))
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

	hardConcentration := item.IndustryWeight > industryHardLimit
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
			setAction(&item, "research", "补仓研究候选", "medium", 1)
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

	item.Confidence = confidenceFor(holding, item.Valuation, item.FundamentalStatus)
	return item
}

// BuyEligible is only a mechanical screen. Quality evidence and the shared
// portfolio budget are checked later, after all security reviews are collected.
func applyDataAndBuyGuards(item *domain.PortfolioAdviceItem, holding domain.PortfolioHolding, summary domain.PortfolioAdviceSummary, complete bool, now time.Time) {
	item.BuyBlockedReasons = []string{}
	item.WeightsReliable = summary.PricesReady
	if !complete {
		item.ActualWeight, item.IndustryWeight, item.WeightDrift = 0, 0, 0
		item.PositionState = "unpriced"
		setAction(item, "watch", "补齐组合行情", "data", 0)
		item.Rationale = []string{"组合存在缺价或无效持仓，不能用局部市值计算完整仓位。"}
	}
	if !summary.PricesReady {
		item.Confidence = "low"
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "组合行情不完整、过期或日期未核验")
	}
	if summary.PricesReady && holding.TargetPercentage > 0 && holding.Type != "cash" {
		gap := summary.TotalValue*holding.TargetPercentage/100 - item.MarketValue
		item.TargetGapValue = &gap
	}
	if holding.Type != "stock" {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "只新增股票，非股票资产不加仓")
		if item.Action == "research" || item.Action == "add" {
			setAction(item, "hold", "存量过渡，不再新增", "low", 3)
		}
	}
	if item.PositionState != "underweight" || holding.TargetPercentage <= 0 {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "未设置有效目标或未低于目标容忍带")
	}
	if item.ActualWeight >= singleStockAddLimit || item.IndustryWeight >= industryHardLimit {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "单股或行业已达到新增仓位上限")
	}
	if strings.TrimSpace(holding.Industry) == "" && strings.TrimSpace(holding.Sector) == "" {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "缺少行业分类，无法核验集中度")
	}
	if !valuationReady(item.Valuation, now) {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "估值日期、样本或 PE/PB 双低分位条件未通过；历史分位不等于内在价值")
	}
	if summary.AvailableCash <= 0 {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "扣除现金保留额后没有已记录的可用现金")
	}
	if !priceFresh(holding, now) {
		item.BuyBlockedReasons = append(item.BuyBlockedReasons, "当前标的行情不可用或日期未核验")
	}
	item.BuyEligible = len(item.BuyBlockedReasons) == 0
}

func priceFresh(holding domain.PortfolioHolding, now time.Time) bool {
	if _, ok := holdingPrice(holding); !ok {
		return false
	}
	if holding.Type == "cash" {
		return true
	}
	return !holding.PriceStale && holding.LastUpdate != nil && !holding.LastUpdate.After(now.Add(5*time.Minute)) && now.Sub(*holding.LastUpdate) <= 72*time.Hour
}

func valuationReady(v *domain.ValuationAssessment, now time.Time) bool {
	if v == nil || v.Zone != "low" || v.SampleSize < 120 || v.Warning != "" || v.PEPercentile == nil || v.PBPercentile == nil {
		return false
	}
	for _, percentile := range []*float64{v.PEPercentile, v.PBPercentile, v.Score} {
		if percentile == nil || !finite(*percentile) || *percentile < 0 || *percentile > lowValuationCutoff {
			return false
		}
	}
	date, err := time.ParseInLocation("20060102", strings.ReplaceAll(v.TradeDate, "-", ""), now.Location())
	return err == nil && !date.After(now) && now.Sub(date) <= 10*24*time.Hour && !v.UpdatedAt.IsZero() && !v.UpdatedAt.After(now.Add(5*time.Minute)) && now.Sub(v.UpdatedAt) <= 72*time.Hour
}

func setAction(item *domain.PortfolioAdviceItem, action, label, urgency string, priority int) {
	item.Action = action
	item.ActionLabel = label
	item.Urgency = urgency
	item.Priority = priority
}

func holdingPrice(holding domain.PortfolioHolding) (float64, bool) {
	if !finite(holding.Amount) || holding.Amount < 0 {
		return 0, false
	}
	if holding.Type == "cash" {
		return 1, true
	}
	if holding.CurrentPrice == nil || !finite(*holding.CurrentPrice) || *holding.CurrentPrice <= 0 || !finite(*holding.CurrentPrice*holding.Amount) {
		return 0, false
	}
	return *holding.CurrentPrice, true
}

func toleranceFor(target float64) float64 {
	value := math.Max(minimumTolerance, math.Min(maximumTolerance, target*targetToleranceRatio))
	return math.Round(value*10) / 10
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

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
