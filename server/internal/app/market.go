package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
	"github.com/tomasyang/cny-warden/server/internal/provider"
)

//go:embed prompts/dual_market_quality.md
var dualMarketQualityPrompt string

const (
	marketUniverseCacheKey = "market:universe:v3"
	marketScanCacheKey     = "market:scan:latest:v1"
	marketMethodology      = "apply-shengjing-portfolio-method + analyze-zhangxinmin-financial-report"
)

type MarketQuery struct {
	Search, Market, Industry, Grade, StateCapital, Sort, Direction string
	Page, PageSize                                                 int
}

type marketBatchInput struct {
	AsOf      time.Time               `json:"asOf"`
	TradeDate string                  `json:"tradeDate"`
	Evidence  []domain.MarketEvidence `json:"recentNewsAnnouncementsAndMacro"`
	Items     []domain.MarketStock    `json:"items"`
}

type marketBatchOutput struct {
	Items []domain.MarketQualityRating `json:"items"`
}

type marketBatchResult struct {
	start, end int
	ratings    []domain.MarketQualityRating
	usage      provider.DeepSeekUsage
	warning    string
	err        error
}

type marketMonthlyUsage struct {
	Month string                 `json:"month"`
	Usage domain.MarketScanUsage `json:"usage"`
}

func (s *Service) MarketStocks(ctx context.Context, query MarketQuery, force bool) (domain.MarketPage, error) {
	universe, err := s.loadMarketUniverse(ctx, force)
	if err != nil {
		return domain.MarketPage{}, err
	}
	ratings := s.latestMarketRatings(ctx)
	items := make([]domain.MarketStock, 0, len(universe.Items))
	markets, industries := map[string]struct{}{}, map[string]struct{}{}
	search := strings.ToLower(strings.TrimSpace(query.Search))
	for _, item := range universe.Items {
		markets[item.Market] = struct{}{}
		if item.Industry != "" {
			industries[item.Industry] = struct{}{}
		}
		if rating, found := ratings[item.Code]; found {
			copy := rating
			item.Rating = &copy
		}
		if search != "" && !strings.Contains(strings.ToLower(item.Code+item.Name+item.Industry+item.Controller), search) {
			continue
		}
		if query.Market != "" && item.Market != query.Market {
			continue
		}
		if query.Industry != "" && item.Industry != query.Industry {
			continue
		}
		if !matchesStateCapital(item.StateCapitalType, query.StateCapital) {
			continue
		}
		grade := "N"
		if item.Rating != nil {
			grade = item.Rating.Grade
		}
		if query.Grade != "" && grade != query.Grade {
			continue
		}
		items = append(items, item)
	}
	sortMarketStocks(items, query.Sort, query.Direction)
	page, pageSize := query.Page, query.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	total := len(items)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	s.populateTodayLimits(ctx, items[start:end], force)
	return domain.MarketPage{
		Items: items[start:end], Total: total, Page: page, PageSize: pageSize,
		TradeDate: universe.TradeDate, GeneratedAt: universe.GeneratedAt, RawCount: universe.RawCount,
		ExcludedSmallCap: universe.ExcludedSmallCap, ExcludedST: universe.ExcludedST,
		Markets: sortedKeys(markets), Industries: sortedKeys(industries), Scan: s.MarketScanStatus(ctx),
	}, nil
}

func (s *Service) loadMarketUniverse(ctx context.Context, force bool) (domain.MarketUniverse, error) {
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, marketUniverseCacheKey, false); err == nil && found {
			var universe domain.MarketUniverse
			if json.Unmarshal(payload, &universe) == nil {
				return enrichMarketUniverse(universe), nil
			}
		}
	}
	universe, err := s.tushare.MarketUniverse(ctx)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, marketUniverseCacheKey, true); found {
			var stale domain.MarketUniverse
			if json.Unmarshal(payload, &stale) == nil {
				return enrichMarketUniverse(stale), nil
			}
		}
		return domain.MarketUniverse{}, err
	}
	universe = enrichMarketUniverse(universe)
	if payload, marshalErr := json.Marshal(universe); marshalErr == nil {
		_ = s.store.PutCache(ctx, marketUniverseCacheKey, "tushare_market", payload, 18*time.Hour)
	}
	return universe, nil
}

func enrichMarketUniverse(universe domain.MarketUniverse) domain.MarketUniverse {
	for index := range universe.Items {
		typeName, label := classifyStateCapital(universe.Items[index].Controller, universe.Items[index].ControllerType)
		universe.Items[index].StateCapitalType = typeName
		universe.Items[index].StateCapitalLabel = label
	}
	return universe
}

func classifyStateCapital(controller, controllerType string) (string, string) {
	name := strings.TrimSpace(controller)
	kind := strings.TrimSpace(controllerType)
	directSASAC := strings.Contains(name, "国有资产监督管理委员会") || strings.Contains(name, "国资委")

	switch {
	case strings.Contains(kind, "中央国企"):
		if directSASAC {
			return "central", "国务院国资委"
		}
		return "central", "中央国资"
	case strings.Contains(kind, "地方国企"):
		if directSASAC {
			return "local", "地方国资委"
		}
		return "local", "地方国资"
	case directSASAC && (strings.Contains(name, "国务院") || strings.Contains(name, "中央")):
		return "central", "国务院国资委"
	case directSASAC:
		return "local", "地方国资委"
	case strings.Contains(kind, "国有") || strings.Contains(kind, "国资"):
		return "other", "国资背景"
	default:
		return "", ""
	}
}

func matchesStateCapital(typeName, filter string) bool {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "central":
		return typeName == "central"
	case "local":
		return typeName == "local"
	case "state":
		return typeName != ""
	case "non_state":
		return typeName == ""
	default:
		return true
	}
}

func sortMarketStocks(items []domain.MarketStock, field, direction string) {
	desc := strings.ToLower(direction) != "asc"
	compare := func(a, b domain.MarketStock) bool {
		var left, right float64
		switch field {
		case "pe":
			left, right = pointerValue(a.PETTM), pointerValue(b.PETTM)
		case "pb":
			left, right = pointerValue(a.PB), pointerValue(b.PB)
		case "change":
			left, right = pointerValue(a.ChangePercent), pointerValue(b.ChangePercent)
		case "dividend":
			left, right = pointerValue(a.DividendYield), pointerValue(b.DividendYield)
		case "rating":
			left, right = gradeScore(a.Rating), gradeScore(b.Rating)
		default:
			left, right = pointerValue(a.TotalMarketValue), pointerValue(b.TotalMarketValue)
		}
		if left == right {
			return a.Code < b.Code
		}
		if desc {
			return left > right
		}
		return left < right
	}
	sort.SliceStable(items, func(i, j int) bool { return compare(items[i], items[j]) })
}

func pointerValue(value *float64) float64 {
	if value == nil {
		return -1e100
	}
	return *value
}

func gradeScore(rating *domain.MarketQualityRating) float64 {
	if rating == nil {
		return 0
	}
	return map[string]float64{"A": 4, "B": 3, "C": 2, "D": 1, "N": 0}[rating.Grade]
}

func sortedKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func (s *Service) latestMarketRatings(ctx context.Context) map[string]domain.MarketQualityRating {
	result := map[string]domain.MarketQualityRating{}
	payload, found, _, err := s.store.GetCache(ctx, marketScanCacheKey, true)
	if err != nil || !found {
		return result
	}
	var snapshot domain.MarketScanSnapshot
	if json.Unmarshal(payload, &snapshot) != nil {
		return result
	}
	for _, rating := range snapshot.Ratings {
		applyMarketShengjingStage(&rating)
		result[rating.Code] = rating
	}
	return result
}

func (s *Service) TriggerMarketScan(force bool) error {
	s.marketScanMu.Lock()
	if s.marketScan.Running {
		s.marketScanMu.Unlock()
		return errors.New("市场扫描正在运行")
	}
	s.marketScan.Running = true
	s.marketScan.Stage = "准备全市场数据"
	s.marketScan.LastError = ""
	s.marketScanMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
		defer cancel()
		err := s.runMarketScan(ctx, force)
		s.marketScanMu.Lock()
		s.marketScan.Running = false
		s.marketScan.LastRun = time.Now()
		s.marketScan.LastError = errorText(err)
		if err != nil {
			s.marketScan.Stage = "扫描失败"
		} else {
			s.marketScan.Stage = "扫描完成"
		}
		s.marketScanMu.Unlock()
		if err != nil {
			s.logger.Warn("market quality scan failed", "error", err)
		} else {
			s.logger.Info("market quality scan completed")
		}
	}()
	return nil
}

func (s *Service) runMarketScan(ctx context.Context, force bool) error {
	if !s.deepseek.Enabled() {
		return errors.New("DeepSeek API 未配置")
	}
	universe, err := s.loadMarketUniverse(ctx, force)
	if err != nil {
		return err
	}
	ratings := s.latestMarketRatings(ctx)
	warnings := []string{"全市场评级是结构化指标初筛，不替代公司详情页的完整财报与治理证据复核。"}
	s.updateMarketScanProgress("缓存新闻、公告与宏观背景", 0, len(universe.Items), domain.MarketScanUsage{})
	globalEvidence, contextWarnings := s.marketGlobalContext(ctx, universe, force)
	warnings = append(warnings, contextWarnings...)
	s.updateMarketScanProgress("缓存财务指标", 0, len(universe.Items), domain.MarketScanUsage{})
	for index := range universe.Items {
		financials, fetchErr := s.marketFinancials(ctx, universe.Items[index].Code, false)
		if fetchErr != nil {
			if len(warnings) < 12 {
				warnings = append(warnings, universe.Items[index].Code+" 财务指标不可用："+fetchErr.Error())
			}
		} else {
			universe.Items[index].Financials = financials
		}
		if (index+1)%25 == 0 || index+1 == len(universe.Items) {
			s.updateMarketScanProgress("缓存财务指标", index+1, len(universe.Items), domain.MarketScanUsage{})
		}
	}
	usage := domain.MarketScanUsage{}
	completed := 0
	for waveStart := 0; waveStart < len(universe.Items); {
		monthly := s.marketMonthlyUsage(ctx)
		remainingBudget := s.cfg.MarketScanBudget - monthly.Usage.EstimatedCostCNY
		if remainingBudget < 0.5 {
			warnings = append(warnings, fmt.Sprintf("达到市场扫描月度预算上限 ¥%.2f，剩余标的沿用旧评级或显示 N。", s.cfg.MarketScanBudget))
			break
		}
		wave := make([][2]int, 0, 3)
		nextStart := waveStart
		for len(wave) < 3 && nextStart < len(universe.Items) && remainingBudget >= float64(len(wave)+1)*0.5 {
			end := nextStart + s.cfg.MarketBatchSize
			if end > len(universe.Items) {
				end = len(universe.Items)
			}
			wave = append(wave, [2]int{nextStart, end})
			nextStart = end
		}
		if len(wave) == 0 {
			break
		}
		results := make(chan marketBatchResult, len(wave))
		for _, bounds := range wave {
			start, end := bounds[0], bounds[1]
			go func() {
				batch := universe.Items[start:end]
				evidence := append([]domain.MarketEvidence{}, globalEvidence...)
				announcements, announcementErr := s.marketAnnouncementEvidence(ctx, batch, force)
				warning := ""
				if announcementErr != nil {
					warning = fmt.Sprintf("批次 %d-%d 公告不可用：%v", start+1, end, announcementErr)
				} else {
					evidence = append(evidence, announcements...)
				}
				payload, _ := json.Marshal(marketBatchInput{AsOf: time.Now(), TradeDate: universe.TradeDate, Evidence: evidence, Items: batch})
				content, _, batchUsage, callErr := s.deepseek.AnalyzeJSON(ctx, dualMarketQualityPrompt, "请对下面这批股票逐只完成双方法质地初筛，只返回 JSON：", payload)
				if callErr != nil {
					results <- marketBatchResult{start: start, end: end, warning: warning, err: callErr}
					return
				}
				validated, normalizeErr := normalizeMarketBatch(content, batch, evidence, time.Now())
				results <- marketBatchResult{start: start, end: end, ratings: validated, usage: batchUsage, warning: warning, err: normalizeErr}
			}()
		}
		waveResults := make([]marketBatchResult, 0, len(wave))
		for range wave {
			waveResults = append(waveResults, <-results)
		}
		sort.Slice(waveResults, func(i, j int) bool { return waveResults[i].start < waveResults[j].start })
		for _, result := range waveResults {
			completed += result.end - result.start
			if result.warning != "" {
				warnings = append(warnings, result.warning)
			}
			if result.err != nil {
				warnings = append(warnings, fmt.Sprintf("批次 %d-%d 失败：%v", result.start+1, result.end, result.err))
				continue
			}
			for _, rating := range result.ratings {
				ratings[rating.Code] = rating
			}
			cost := float64(result.usage.PromptTokens)/1_000_000*s.cfg.MarketInputPrice + float64(result.usage.CompletionTokens)/1_000_000*s.cfg.MarketOutputPrice
			usage.PromptTokens += result.usage.PromptTokens
			usage.CompletionTokens += result.usage.CompletionTokens
			usage.TotalTokens += result.usage.TotalTokens
			usage.EstimatedCostCNY += cost
			s.addMarketMonthlyUsage(ctx, result.usage, cost)
		}
		snapshot := marketSnapshot(universe, ratings, usage, warnings, s.deepseek.Model())
		s.saveMarketSnapshot(ctx, snapshot)
		s.updateMarketScanProgress("DeepSeek 双方法评级", completed, len(universe.Items), usage)
		waveStart = nextStart
	}
	snapshot := marketSnapshot(universe, ratings, usage, warnings, s.deepseek.Model())
	snapshot.CompletedAt = time.Now()
	s.saveMarketSnapshot(ctx, snapshot)
	return nil
}

func (s *Service) marketFinancials(ctx context.Context, code string, force bool) ([]domain.FinancialMetrics, error) {
	key := "market:financial:" + code
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var items []domain.FinancialMetrics
			if json.Unmarshal(payload, &items) == nil {
				return items, nil
			}
		}
	}
	items, err := s.tushare.FinancialHistory(ctx, code, 4)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			var stale []domain.FinancialMetrics
			if json.Unmarshal(payload, &stale) == nil {
				return stale, nil
			}
		}
		return nil, err
	}
	if payload, marshalErr := json.Marshal(items); marshalErr == nil {
		_ = s.store.PutCache(ctx, key, "tushare_fina_indicator", payload, 21*24*time.Hour)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(350 * time.Millisecond):
	}
	return items, nil
}

func normalizeMarketBatch(content []byte, input []domain.MarketStock, evidence []domain.MarketEvidence, now time.Time) ([]domain.MarketQualityRating, error) {
	cleaned := strings.TrimSpace(string(content))
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	var output marketBatchOutput
	if err := json.Unmarshal([]byte(strings.TrimSpace(cleaned)), &output); err != nil {
		return nil, err
	}
	allowed := map[string]domain.MarketStock{}
	for _, item := range input {
		allowed[item.Code] = item
	}
	allowedEvidence := make(map[string]domain.MarketEvidence, len(evidence))
	for _, item := range evidence {
		if item.ID != "" {
			allowedEvidence[item.ID] = item
		}
	}
	byCode := map[string]domain.MarketQualityRating{}
	for _, rating := range output.Items {
		stock, found := allowed[domain.NormalizeCode(rating.Code)]
		if !found {
			continue
		}
		rating.Code = stock.Code
		rating.Grade = normalizeMarketGrade(rating.Grade)
		rating.Confidence = enumOr(rating.Confidence, []string{"low", "medium", "high"}, "low")
		rating.ShengjingStatus = enumOr(rating.ShengjingStatus, []string{"supported", "uncertain", "broken"}, "uncertain")
		if rating.ShengjingStatus == "supported" {
			rating.ShengjingStatus = "uncertain"
		}
		rating.ZhangStatus = enumOr(rating.ZhangStatus, []string{"positive", "neutral", "negative", "uncertain"}, "uncertain")
		rating.EventStatus = enumOr(rating.EventStatus, []string{"positive", "neutral", "negative", "uncertain"}, "uncertain")
		rating.MacroStatus = enumOr(rating.MacroStatus, []string{"favorable", "neutral", "adverse", "uncertain"}, "uncertain")
		rating.ValuationZone = enumOr(rating.ValuationZone, []string{"low", "fair", "high", "unknown"}, "unknown")
		rating.ContextEvidence = normalizeMarketEvidence(rating.ContextEvidence, allowedEvidence, stock.Code, 4)
		rating.ContextAsOf = now
		if !hasCompanyEventEvidence(rating.ContextEvidence, stock.Code) {
			rating.MissingEvidence = append(rating.MissingEvidence, "近45日公司新闻/公告未覆盖或无重大事项")
		}
		if hasCriticalAnnouncement(evidence, stock.Code) {
			if rating.Grade == "B" {
				rating.Grade = "C"
			}
			rating.Confidence = "low"
			rating.RiskSignals = append([]string{"近45日存在重大监管、退市或持续经营类公告，需人工核验原文"}, rating.RiskSignals...)
		}
		if rating.MacroStatus == "adverse" && rating.EventStatus == "negative" && rating.Grade == "B" {
			rating.Grade = "C"
		}
		if specializedFinancialIndustry(stock.Industry) {
			rating.ZhangStatus = "uncertain"
			rating.Confidence = "low"
			if rating.Grade == "B" {
				rating.Grade = "C"
			}
			rating.MissingEvidence = append([]string{"缺少资本充足率、不良率等行业专用指标"}, rating.MissingEvidence...)
		} else if rating.Grade == "N" && len(stock.Financials) > 0 {
			switch {
			case rating.ShengjingStatus == "broken" || rating.ZhangStatus == "negative":
				rating.Grade = "D"
			case rating.ZhangStatus == "positive" && rating.Confidence != "low" && (rating.ValuationZone == "low" || rating.ValuationZone == "fair"):
				rating.Grade = "B"
			case rating.ZhangStatus == "positive" || rating.ZhangStatus == "neutral":
				rating.Grade = "C"
			}
		}
		rating.PositiveSignals = cleanStrings(rating.PositiveSignals, 3)
		rating.RiskSignals = cleanStrings(rating.RiskSignals, 3)
		rating.MissingEvidence = cleanStrings(rating.MissingEvidence, 3)
		rating.GeneratedAt = now
		if len(stock.Financials) > 0 {
			rating.FinancialPeriod = stock.Financials[0].ReportDate
		}
		if strings.TrimSpace(rating.Summary) == "" {
			rating.Grade = "N"
			rating.Summary = "结构化证据不足，等待完整复核。"
		}
		applyMarketShengjingStage(&rating)
		byCode[stock.Code] = rating
	}
	result := make([]domain.MarketQualityRating, 0, len(input))
	for _, stock := range input {
		if rating, found := byCode[stock.Code]; found {
			result = append(result, rating)
		} else {
			period := ""
			if len(stock.Financials) > 0 {
				period = stock.Financials[0].ReportDate
			}
			rating := domain.MarketQualityRating{Code: stock.Code, Grade: "N", Confidence: "low", ShengjingStatus: "uncertain", ZhangStatus: "uncertain", EventStatus: "uncertain", MacroStatus: "uncertain", ValuationZone: "unknown", Summary: "本批返回缺失，等待下次扫描。", MissingEvidence: []string{"DeepSeek 未返回该标的"}, FinancialPeriod: period, ContextAsOf: now, GeneratedAt: now}
			applyMarketShengjingStage(&rating)
			result = append(result, rating)
		}
	}
	return result, nil
}

func applyMarketShengjingStage(rating *domain.MarketQualityRating) {
	switch {
	case rating.ShengjingStatus == "broken":
		rating.ShengjingStage = "broken"
		rating.ShengjingReason = "已出现商业逻辑疑似破坏信号，需核验原始公告、财报及其持续性。"
	case rating.Grade == "N":
		rating.ShengjingStage = "insufficient"
		rating.ShengjingReason = "结构化财务或事件数据不足，暂时无法进入方法筛选。"
	case rating.Grade == "D" || rating.ZhangStatus == "negative" || rating.EventStatus == "negative":
		rating.ShengjingStage = "risk_review"
		rating.ShengjingReason = "财务质量、近期事件或商业逻辑存在负面信号，暂不进入研究候选。"
	case rating.Grade == "B" && (rating.ZhangStatus == "positive" || rating.ZhangStatus == "neutral") && (rating.ValuationZone == "low" || rating.ValuationZone == "fair"):
		rating.ShengjingStage = "research_candidate"
		rating.ShengjingReason = "财务质量与估值通过批量初筛；竞争地位、增长来源和股东质量仍需详情页多源验证。"
	default:
		rating.ShengjingStage = "evidence_review"
		rating.ShengjingReason = "当前信号混合或证据缺口较多，继续核验后再决定是否进入研究候选。"
	}
}

func normalizeMarketEvidence(input []domain.MarketEvidence, allowed map[string]domain.MarketEvidence, code string, limit int) []domain.MarketEvidence {
	result := make([]domain.MarketEvidence, 0, min(limit, len(input)))
	seen := map[string]struct{}{}
	for _, reference := range input {
		canonical, found := allowed[strings.TrimSpace(reference.ID)]
		if !found {
			continue
		}
		if canonical.Code != "" && canonical.Code != code {
			continue
		}
		if _, exists := seen[canonical.ID]; exists {
			continue
		}
		seen[canonical.ID] = struct{}{}
		canonical.Impact = enumOr(reference.Impact, []string{"positive", "negative", "neutral"}, "neutral")
		canonical.Reason = strings.TrimSpace(reference.Reason)
		if len([]rune(canonical.Reason)) > 100 {
			canonical.Reason = string([]rune(canonical.Reason)[:100])
		}
		result = append(result, canonical)
		if len(result) == limit {
			break
		}
	}
	return result
}

func hasCompanyEventEvidence(items []domain.MarketEvidence, code string) bool {
	for _, item := range items {
		if item.Code == code && item.Type == "announcement" {
			return true
		}
	}
	return false
}

func hasCriticalAnnouncement(items []domain.MarketEvidence, code string) bool {
	keywords := []string{"立案调查", "重大违法", "财务造假", "终止上市", "退市风险", "实施ST", "处罚决定", "债务逾期", "破产重整", "暂停生产"}
	for _, item := range items {
		if item.Type != "announcement" || item.Code != code {
			continue
		}
		for _, keyword := range keywords {
			if strings.Contains(item.Title, keyword) {
				return true
			}
		}
	}
	return false
}

func normalizeMarketGrade(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	for _, grade := range []string{"A", "B", "C", "D", "N"} {
		if strings.HasPrefix(value, grade) {
			if grade == "A" {
				return "B"
			}
			return grade
		}
	}
	return "N"
}

func specializedFinancialIndustry(industry string) bool {
	for _, keyword := range []string{"银行", "保险", "证券", "多元金融"} {
		if strings.Contains(industry, keyword) {
			return true
		}
	}
	return false
}

func marketSnapshot(universe domain.MarketUniverse, ratings map[string]domain.MarketQualityRating, usage domain.MarketScanUsage, warnings []string, model string) domain.MarketScanSnapshot {
	items := make([]domain.MarketQualityRating, 0, len(ratings))
	for _, rating := range ratings {
		items = append(items, rating)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Code < items[j].Code })
	return domain.MarketScanSnapshot{GeneratedAt: time.Now(), Model: model, Methodology: marketMethodology, TradeDate: universe.TradeDate, Total: len(universe.Items), Processed: len(items), Ratings: items, Usage: usage, Warnings: cleanStrings(warnings, 20)}
}

func (s *Service) saveMarketSnapshot(ctx context.Context, snapshot domain.MarketScanSnapshot) {
	if payload, err := json.Marshal(snapshot); err == nil {
		_ = s.store.PutCache(ctx, marketScanCacheKey, "deepseek_market_scan", payload, 365*24*time.Hour)
	}
}

func (s *Service) updateMarketScanProgress(stage string, processed, total int, usage domain.MarketScanUsage) {
	s.marketScanMu.Lock()
	s.marketScan.Stage, s.marketScan.Processed, s.marketScan.Total, s.marketScan.Usage = stage, processed, total, usage
	s.marketScanMu.Unlock()
}

func (s *Service) MarketScanStatus(ctx context.Context) domain.MarketScanStatus {
	s.marketScanMu.RLock()
	status := s.marketScan
	s.marketScanMu.RUnlock()
	monthly := s.marketMonthlyUsage(ctx)
	status.MonthlyBudgetCNY = s.cfg.MarketScanBudget
	status.MonthlySpentCNY = monthly.Usage.EstimatedCostCNY
	if status.LastRun.IsZero() {
		if payload, found, _, _ := s.store.GetCache(ctx, marketScanCacheKey, true); found {
			var snapshot domain.MarketScanSnapshot
			if json.Unmarshal(payload, &snapshot) == nil {
				status.LastRun = snapshot.CompletedAt
				if !status.Running {
					status.Processed, status.Total, status.Usage = snapshot.Processed, snapshot.Total, snapshot.Usage
				}
			}
		}
	}
	return status
}

func (s *Service) marketMonthlyUsage(ctx context.Context) marketMonthlyUsage {
	month := time.Now().Format("2006-01")
	key := "market:usage:" + month
	if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
		var usage marketMonthlyUsage
		if json.Unmarshal(payload, &usage) == nil {
			return usage
		}
	}
	return marketMonthlyUsage{Month: month}
}

func (s *Service) addMarketMonthlyUsage(ctx context.Context, usage provider.DeepSeekUsage, cost float64) {
	monthly := s.marketMonthlyUsage(ctx)
	monthly.Usage.PromptTokens += usage.PromptTokens
	monthly.Usage.CompletionTokens += usage.CompletionTokens
	monthly.Usage.TotalTokens += usage.TotalTokens
	monthly.Usage.EstimatedCostCNY += cost
	if payload, err := json.Marshal(monthly); err == nil {
		_ = s.store.PutCache(ctx, "market:usage:"+monthly.Month, "deepseek_usage", payload, 400*24*time.Hour)
	}
}

func nextMarketScan(now time.Time, hour, minute int) time.Time {
	for offset := 0; offset <= 7; offset++ {
		day := now.AddDate(0, 0, offset)
		if day.Weekday() != time.Tuesday && day.Weekday() != time.Friday {
			continue
		}
		candidate := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, now.Location())
		if candidate.After(now) {
			return candidate
		}
	}
	return now.Add(7 * 24 * time.Hour)
}

func (s *Service) runMarketScanSchedule(ctx context.Context) {
	for {
		next := nextMarketScan(time.Now(), s.cfg.MarketScanHour, s.cfg.MarketScanMinute)
		s.marketScanMu.Lock()
		s.marketScan.NextRun = next
		s.marketScanMu.Unlock()
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			status := s.MarketScanStatus(ctx)
			if !marketScanSlotCompleted(status.LastRun, next) {
				_ = s.TriggerMarketScan(false)
			}
		}
	}
}

func marketScanSlotCompleted(lastRun, slot time.Time) bool {
	return !lastRun.IsZero() && !lastRun.Before(slot)
}

func (s *Service) populateTodayLimits(ctx context.Context, items []domain.MarketStock, force bool) {
	date := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("20060102")
	key := "market:today-limits:" + date
	var limits map[string]domain.MarketLimitDay
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			_ = json.Unmarshal(payload, &limits)
		}
	}
	if limits == nil {
		fetched, err := s.tushare.CurrentSessionLimits(ctx, date)
		if err == nil {
			limits = fetched
			if len(limits) > 0 {
				if payload, err := json.Marshal(limits); err == nil {
					_ = s.store.PutCache(ctx, key, "tushare_stk_limit", payload, 10*time.Minute)
				}
			}
		}
	}
	for i := range items {
		day, found := limits[items[i].TSCode]
		if !found {
			day = domain.MarketLimitDay{TradeDate: date, Status: "unknown"}
		}
		items[i].TodayLimit = &day
	}
}
