package app

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

//go:embed prompts/shengjing_portfolio.md
var shengjingPortfolioPrompt string

const (
	aiMethodology   = "apply-shengjing-portfolio-method"
	aiReviewVersion = "v3-per-security-evidence"
)

type aiEvidence struct {
	Sources  []aiEvidenceSource `json:"sources"`
	Warnings []string           `json:"warnings,omitempty"`
}

type aiEvidenceSource struct {
	ID      string      `json:"id"`
	Type    string      `json:"type"`
	Title   string      `json:"title"`
	URL     string      `json:"url,omitempty"`
	Date    string      `json:"date,omitempty"`
	Data    interface{} `json:"data,omitempty"`
	Excerpt string      `json:"excerpt,omitempty"`
}

type aiPortfolioInput struct {
	AsOf              time.Time                         `json:"asOf"`
	PortfolioRevision int64                             `json:"portfolioRevision"`
	Methodology       domain.PortfolioAdviceMethodology `json:"methodology"`
	Summary           domain.PortfolioAdviceSummary     `json:"summary"`
	Warnings          []string                          `json:"warnings"`
	Holdings          []domain.PortfolioAdviceItem      `json:"holdings"`
	Evidence          map[string]aiEvidence             `json:"evidenceByInvestmentId"`
}

type aiModelItem struct {
	InvestmentID    string             `json:"investmentId"`
	Action          string             `json:"action"`
	ThesisStatus    string             `json:"thesisStatus"`
	Confidence      string             `json:"confidence"`
	Rationale       []string           `json:"rationale"`
	MissingEvidence []string           `json:"missingEvidence"`
	ReviewTrigger   string             `json:"reviewTrigger"`
	QualitySummary  string             `json:"qualitySummary"`
	Dimensions      []aiModelDimension `json:"dimensions"`
}

type aiModelDimension struct {
	Key      string            `json:"key"`
	Status   string            `json:"status"`
	Summary  string            `json:"summary"`
	Evidence []aiModelEvidence `json:"evidence"`
}

type aiModelEvidence struct {
	SourceID  string `json:"sourceId"`
	Fact      string `json:"fact"`
	Direction string `json:"direction"`
	Page      int    `json:"page"`
}

type aiModelOutput struct {
	RiskLevel             string        `json:"riskLevel"`
	Confidence            string        `json:"confidence"`
	Summary               string        `json:"summary"`
	PortfolioObservations []string      `json:"portfolioObservations"`
	Limitations           []string      `json:"limitations"`
	Items                 []aiModelItem `json:"items"`
}

func (s *Service) DeepSeekConfigured() bool {
	return s.deepseek.Enabled()
}

func (s *Service) LatestPortfolioAIAnalysis(ctx context.Context) (domain.PortfolioAIAnalysis, bool, error) {
	state, err := s.store.LoadPortfolio(ctx)
	if err != nil {
		return domain.PortfolioAIAnalysis{}, false, err
	}
	return s.loadPortfolioAIAnalysis(ctx, state, true)
}

func (s *Service) PortfolioAIAnalysis(ctx context.Context, force bool) (domain.PortfolioAIAnalysis, error) {
	if !s.deepseek.Enabled() {
		return domain.PortfolioAIAnalysis{}, errors.New("DeepSeek API 未配置")
	}
	s.aiMu.Lock()
	defer s.aiMu.Unlock()

	state, err := s.store.LoadPortfolio(ctx)
	if err != nil {
		return domain.PortfolioAIAnalysis{}, err
	}
	if !state.Initialized || len(state.Investments) == 0 {
		return domain.PortfolioAIAnalysis{}, errors.New("当前没有可分析的后端持仓")
	}
	if !force {
		if cached, found, err := s.loadPortfolioAIAnalysis(ctx, state, false); err == nil && found {
			return cached, nil
		}
	}

	advice, err := s.PortfolioAdvice(ctx, false)
	if err != nil {
		return domain.PortfolioAIAnalysis{}, err
	}
	evidence := s.collectAIEvidence(ctx, advice.Items)
	if universe, universeErr := s.loadMarketUniverse(ctx, false); universeErr == nil {
		contextEvidence, contextWarnings := s.marketGlobalContext(ctx, universe, false)
		for investmentID, entry := range evidence {
			for _, item := range contextEvidence {
				entry.Sources = append(entry.Sources, aiEvidenceSource{
					ID: item.ID, Type: item.Type, Title: item.Title, URL: item.URL, Date: item.Date,
					Data: map[string]string{"summary": item.Summary, "source": item.Source},
				})
			}
			entry.Warnings = append(entry.Warnings, contextWarnings...)
			evidence[investmentID] = entry
		}
	} else {
		advice.Warnings = append(advice.Warnings, "市场新闻与宏观背景不可用："+universeErr.Error())
	}
	analysis, err := s.analyzePortfolioBySecurity(ctx, advice, state, evidence, force)
	if err != nil {
		if stale, found, cacheErr := s.loadPortfolioAIAnalysis(ctx, state, true); cacheErr == nil && found {
			stale.Stale = true
			stale.Limitations = append(stale.Limitations, "DeepSeek 刷新失败，当前显示上次缓存："+err.Error())
			return stale, nil
		}
		return domain.PortfolioAIAnalysis{}, err
	}
	encoded, err := json.Marshal(analysis)
	if err == nil {
		err = s.store.PutCache(ctx, portfolioAIKey(state), "deepseek", encoded, s.cfg.AIAnalysisTTL)
	}
	if err != nil {
		s.logger.Warn("save portfolio AI analysis failed", "error", err)
	}
	s.scheduleMu.Lock()
	s.aiLastRun = analysis.GeneratedAt
	s.aiLastError = ""
	s.scheduleMu.Unlock()
	return analysis, nil
}

func (s *Service) loadPortfolioAIAnalysis(ctx context.Context, state domain.PortfolioState, allowExpired bool) (domain.PortfolioAIAnalysis, bool, error) {
	payload, found, expired, err := s.store.GetCache(ctx, portfolioAIKey(state), allowExpired)
	if err != nil || !found {
		return domain.PortfolioAIAnalysis{}, false, err
	}
	var analysis domain.PortfolioAIAnalysis
	if err := json.Unmarshal(payload, &analysis); err != nil {
		return domain.PortfolioAIAnalysis{}, false, err
	}
	analysis.Cached = true
	analysis.Stale = expired
	for index := range analysis.Items {
		item := &analysis.Items[index]
		if item.QualityRating == "N" {
			item.Dimensions = []domain.QualityDimension{}
		}
		item.QualitySummary = qualitySummaryWithDimensions(item.QualityRating, item.QualitySummary, item.Dimensions)
		item.MissingEvidence = reconcileMissingEvidence(item.MissingEvidence, item.Dimensions)
	}
	return analysis, true, nil
}

func portfolioAIKey(state domain.PortfolioState) string {
	return fmt.Sprintf("portfolio-ai:%s:%s:%s", aiMethodology, aiReviewVersion, portfolioFingerprint(state.Investments))
}

type securityAIResult struct {
	index int
	item  domain.PortfolioAIItem
	usage domain.PortfolioAIUsage
	model string
	err   error
}

func (s *Service) analyzePortfolioBySecurity(ctx context.Context, advice domain.PortfolioAdvice, state domain.PortfolioState, evidence map[string]aiEvidence, force bool) (domain.PortfolioAIAnalysis, error) {
	now := time.Now()
	results := make(chan securityAIResult, len(advice.Items))
	semaphore := make(chan struct{}, min(3, max(1, s.cfg.MaxConcurrency)))
	var wait sync.WaitGroup
	for index, item := range advice.Items {
		if item.AssetType != "stock" {
			results <- securityAIResult{index: index, item: nonStockAIItem(item)}
			continue
		}
		wait.Add(1)
		go func(index int, item domain.PortfolioAdviceItem) {
			defer wait.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				results <- securityAIResult{index: index, err: ctx.Err()}
				return
			}
			result := s.analyzeSingleSecurity(ctx, advice, state, item, evidence[item.InvestmentID], force)
			result.index = index
			results <- result
		}(index, item)
	}
	wait.Wait()
	close(results)

	ordered := make([]securityAIResult, len(advice.Items))
	limitations := cleanStrings(advice.Warnings, 8)
	models := map[string]struct{}{}
	usage := domain.PortfolioAIUsage{}
	successfulStocks := 0
	for result := range results {
		ordered[result.index] = result
		if result.err != nil {
			base := advice.Items[result.index]
			ordered[result.index].item = failedSecurityAIItem(base)
			limitations = append(limitations, base.Name+"复核失败："+result.err.Error())
			continue
		}
		if advice.Items[result.index].AssetType == "stock" {
			successfulStocks++
		}
		usage.PromptTokens += result.usage.PromptTokens
		usage.CompletionTokens += result.usage.CompletionTokens
		usage.TotalTokens += result.usage.TotalTokens
		if result.model != "" {
			models[result.model] = struct{}{}
		}
	}
	if successfulStocks == 0 {
		return domain.PortfolioAIAnalysis{}, errors.New("所有股票的逐标的质地复核均失败")
	}

	items := make([]domain.PortfolioAIItem, 0, len(ordered))
	for _, result := range ordered {
		items = append(items, result.item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return aiActionPriority(items[i].Action) < aiActionPriority(items[j].Action)
	})
	modelNames := sortedKeys(models)
	model := s.deepseek.Model()
	if len(modelNames) > 0 {
		model = strings.Join(modelNames, ",")
	}
	analysis := summarizeSecurityAnalyses(items, state.Revision, now, model)
	analysis.Limitations = cleanStrings(limitations, 10)
	analysis.Usage = usage
	return analysis, nil
}

func (s *Service) analyzeSingleSecurity(ctx context.Context, advice domain.PortfolioAdvice, state domain.PortfolioState, item domain.PortfolioAdviceItem, evidence aiEvidence, force bool) securityAIResult {
	key := securityAIKey(item, evidence)
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var cached domain.PortfolioAIItem
			if json.Unmarshal(payload, &cached) == nil {
				return securityAIResult{item: cached, model: s.deepseek.Model()}
			}
		}
	}
	singleAdvice := advice
	singleAdvice.Items = []domain.PortfolioAdviceItem{item}
	input := aiPortfolioInput{
		AsOf:              time.Now(),
		PortfolioRevision: state.Revision,
		Methodology:       advice.Methodology,
		Summary:           advice.Summary,
		Warnings:          append(advice.Warnings, evidence.Warnings...),
		Holdings:          singleAdvice.Items,
		Evidence:          map[string]aiEvidence{item.InvestmentID: evidence},
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return securityAIResult{err: err}
	}
	content, model, usage, err := s.deepseek.Analyze(ctx, shengjingPortfolioPrompt, payload)
	if err != nil {
		if stale, found, _, cacheErr := s.store.GetCache(ctx, key, true); cacheErr == nil && found {
			var cached domain.PortfolioAIItem
			if json.Unmarshal(stale, &cached) == nil {
				cached.MissingEvidence = cleanStrings(append(cached.MissingEvidence, "本次刷新失败，沿用相同证据版本的缓存"), 8)
				return securityAIResult{item: cached, model: model}
			}
		}
		return securityAIResult{err: err}
	}
	normalized, err := normalizeAIOutput(content, singleAdvice, model, state.Revision, time.Now(), input.Evidence)
	if err != nil || len(normalized.Items) != 1 {
		if err == nil {
			err = errors.New("DeepSeek 未返回当前标的")
		}
		return securityAIResult{err: err}
	}
	result := normalized.Items[0]
	if encoded, marshalErr := json.Marshal(result); marshalErr == nil {
		_ = s.store.PutCache(ctx, key, "deepseek_security_quality", encoded, 30*24*time.Hour)
	}
	return securityAIResult{
		item: result, model: model,
		usage: domain.PortfolioAIUsage{PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens},
	}
}

func securityAIKey(item domain.PortfolioAdviceItem, evidence aiEvidence) string {
	payload, _ := json.Marshal(struct {
		Version  string                     `json:"version"`
		Item     domain.PortfolioAdviceItem `json:"item"`
		Evidence aiEvidence                 `json:"evidence"`
	}{Version: aiReviewVersion, Item: item, Evidence: evidence})
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("portfolio-ai-item:%s:%s:%x", aiMethodology, domain.NormalizeCode(item.Code), sum[:12])
}

func summarizeSecurityAnalyses(items []domain.PortfolioAIItem, revision int64, now time.Time, model string) domain.PortfolioAIAnalysis {
	ratingCounts, actionCounts := map[string]int{}, map[string]int{}
	riskLevel, confidence := "low", "high"
	for _, item := range items {
		ratingCounts[item.QualityRating]++
		actionCounts[item.Action]++
		if item.Action == "exit" || item.Action == "reduce" {
			riskLevel = "high"
		} else if riskLevel == "low" && (item.Action == "pause" || item.QualityRating == "D") {
			riskLevel = "medium"
		}
		if item.Confidence == "low" {
			confidence = "low"
		} else if confidence == "high" && item.Confidence == "medium" {
			confidence = "medium"
		}
	}
	stocks := ratingCounts["A"] + ratingCounts["B"] + ratingCounts["C"] + ratingCounts["D"]
	verified := ratingCounts["A"]
	summary := fmt.Sprintf("已逐标的复核 %d 只股票：%d 只三项质地证据完整，%d 只仍有待核验证据，%d 只出现逻辑破坏信号。", stocks, verified, ratingCounts["B"]+ratingCounts["C"], ratingCounts["D"])
	observations := []string{
		fmt.Sprintf("操作分布：加仓 %d、持有 %d、暂停加仓 %d、研究候选 %d、减仓 %d、退出 %d。", actionCounts["add"], actionCounts["hold"], actionCounts["pause"], actionCounts["research"], actionCounts["reduce"], actionCounts["exit"]),
		"竞争地位、增长来源和股东质量均由逐标的年报及结构化数据验签，组合层规则不会覆盖硬集中度与高估约束。",
	}
	return domain.PortfolioAIAnalysis{
		GeneratedAt: now, PortfolioRevision: revision, Provider: "deepseek", Model: model,
		Methodology: aiMethodology, RiskLevel: riskLevel, Confidence: confidence,
		Summary: summary, PortfolioObservations: observations, Items: items,
		Disclaimer: "AI 复核仅是决策辅助；参考金额未计税费、滑点、整手、流动性和个人现金需求，不会自动执行交易。",
	}
}

func nonStockAIItem(base domain.PortfolioAdviceItem) domain.PortfolioAIItem {
	action := "hold"
	switch base.Action {
	case "reduce":
		action = "reduce"
	case "watch":
		action = "pause"
	case "research", "add", "set_target":
		action = "research"
	}
	valuationZone := "unknown"
	if base.Valuation != nil {
		valuationZone = base.Valuation.Zone
	}
	return domain.PortfolioAIItem{
		InvestmentID: base.InvestmentID, Code: base.Code, Name: base.Name,
		Action: action, ActionLabel: aiActionLabel(action), ThesisStatus: "not_applicable",
		QualityRating: "N", QualitySummary: qualitySummary("N", ""), Dimensions: []domain.QualityDimension{},
		Confidence: base.Confidence, ActualWeight: base.ActualWeight, TargetWeight: base.TargetWeight,
		Industry: base.Industry, IndustryWeight: base.IndustryWeight, ValuationZone: valuationZone,
		ReferenceValue: base.ReferenceAdjustmentValue, Rationale: base.Rationale,
		MissingEvidence: []string{"当前三项公司质地评级仅适用于股票"}, ReviewTrigger: "按组合再平衡周期复核",
	}
}

func failedSecurityAIItem(base domain.PortfolioAdviceItem) domain.PortfolioAIItem {
	item := nonStockAIItem(base)
	item.Action, item.ActionLabel = "research", aiActionLabel("research")
	item.ThesisStatus, item.QualityRating = "uncertain", "C"
	item.QualitySummary = qualitySummary("C", "本次逐标的证据复核失败。")
	item.Dimensions = defaultQualityDimensions("stock")
	item.Confidence = "low"
	item.MissingEvidence = []string{"本次逐标的复核失败，等待后台低价时段重试"}
	item.ReviewTrigger = "下一次每日复核"
	return item
}

func portfolioFingerprint(holdings []domain.PortfolioHolding) string {
	type stableHolding struct {
		ID               string  `json:"id"`
		Code             string  `json:"code"`
		Type             string  `json:"type"`
		Amount           float64 `json:"amount"`
		TargetPercentage float64 `json:"targetPercentage"`
		Sector           string  `json:"sector"`
		Industry         string  `json:"industry"`
	}
	stable := make([]stableHolding, 0, len(holdings))
	for _, holding := range holdings {
		stable = append(stable, stableHolding{
			ID:               holding.ID,
			Code:             domain.NormalizeCode(holding.Code),
			Type:             holding.Type,
			Amount:           holding.Amount,
			TargetPercentage: holding.TargetPercentage,
			Sector:           holding.Sector,
			Industry:         holding.Industry,
		})
	}
	payload, _ := json.Marshal(stable)
	sum := sha256.Sum256(payload)
	return fmt.Sprintf("%x", sum[:12])
}

func (s *Service) collectAIEvidence(ctx context.Context, items []domain.PortfolioAdviceItem) map[string]aiEvidence {
	targets := make([]domain.PortfolioAdviceItem, 0, len(items))
	for _, item := range items {
		if item.AssetType == "stock" {
			targets = append(targets, item)
		}
	}
	result := make(map[string]aiEvidence, len(targets))
	var mu sync.Mutex
	var wait sync.WaitGroup
	semaphore := make(chan struct{}, s.cfg.MaxConcurrency)
	for _, item := range targets {
		wait.Add(1)
		go func(item domain.PortfolioAdviceItem) {
			defer wait.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				return
			}
			entry := aiEvidence{Sources: []aiEvidenceSource{}, Warnings: []string{}}
			if research, stale, err := s.Research(ctx, item.Code, false); err == nil {
				for _, metrics := range research.FinancialHistory {
					entry.Sources = append(entry.Sources, aiEvidenceSource{
						ID: "metric:" + item.Code + ":" + metrics.ReportDate, Type: "financial_metric",
						Title: "Tushare 财务指标 " + metrics.ReportDate, Date: metrics.ReportDate, Data: metrics,
					})
				}
				if stale {
					entry.Warnings = append(entry.Warnings, "财务指标来自过期缓存")
				}
			} else {
				entry.Warnings = append(entry.Warnings, "财务指标不可用："+err.Error())
			}
			qualitySources, qualityWarnings, _ := s.CompanyQualityEvidence(ctx, item.Code, false)
			for _, source := range qualitySources {
				entry.Sources = append(entry.Sources, aiEvidenceSource{
					ID: source.ID, Type: source.Type, Title: source.Title, URL: source.URL,
					Date: source.Date, Data: source.Data,
				})
			}
			entry.Warnings = append(entry.Warnings, qualityWarnings...)
			if announcements, stale, err := s.Announcements(ctx, item.Code, 6, false); err == nil {
				for _, announcement := range announcements {
					sum := sha256.Sum256([]byte(announcement.Date + announcement.Title + announcement.URL))
					entry.Sources = append(entry.Sources, aiEvidenceSource{
						ID: fmt.Sprintf("notice:%x", sum[:8]), Type: "announcement",
						Title: announcement.Title, URL: announcement.URL, Date: announcement.Date,
					})
				}
				if stale {
					entry.Warnings = append(entry.Warnings, "公告来自过期缓存")
				}
			} else {
				entry.Warnings = append(entry.Warnings, "公告不可用："+err.Error())
			}
			if reports, stale, err := s.Reports(ctx, item.Code, 12, false); err == nil {
				for index, report := range reports {
					source := aiEvidenceSource{
						ID: report.ID, Type: "periodic_report", Title: report.Title,
						URL: report.URL, Date: report.DisclosureDate,
					}
					if index == latestFullAnnualReportIndex(reports) {
						if excerpt, extractErr := s.reportExcerpt(ctx, report); extractErr == nil {
							// The full 22k-rune excerpt remains cached for the dedicated
							// financial-report analysis. Per-stock review can retain a broader
							// focused excerpt without diluting other holdings' evidence.
							source.Excerpt = selectReportExcerpt(excerpt, 14000)
						} else {
							entry.Warnings = append(entry.Warnings, "年报原文暂不可提取："+extractErr.Error())
						}
					}
					entry.Sources = append(entry.Sources, source)
				}
				if stale {
					entry.Warnings = append(entry.Warnings, "定期报告目录来自过期缓存")
				}
			} else {
				entry.Warnings = append(entry.Warnings, "定期报告不可用："+err.Error())
			}
			mu.Lock()
			result[item.InvestmentID] = entry
			mu.Unlock()
		}(item)
	}
	wait.Wait()
	return result
}

func latestFullAnnualReportIndex(reports []domain.CompanyReport) int {
	fallback := -1
	for index, report := range reports {
		if report.ReportType == "annual" && !report.IsSummary {
			if fallback < 0 {
				fallback = index
			}
			title := strings.ToLower(report.Title)
			if !strings.Contains(title, "英文") && !strings.Contains(title, "english") {
				return index
			}
		}
	}
	return fallback
}

func normalizeAIOutput(content []byte, advice domain.PortfolioAdvice, model string, revision int64, now time.Time, evidenceByHolding ...map[string]aiEvidence) (domain.PortfolioAIAnalysis, error) {
	cleaned := strings.TrimSpace(string(content))
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	var output aiModelOutput
	if err := json.Unmarshal([]byte(cleaned), &output); err != nil {
		return domain.PortfolioAIAnalysis{}, fmt.Errorf("DeepSeek 未返回有效 JSON: %w", err)
	}
	if strings.TrimSpace(output.Summary) == "" {
		return domain.PortfolioAIAnalysis{}, errors.New("DeepSeek 分析缺少组合摘要")
	}
	result := domain.PortfolioAIAnalysis{
		GeneratedAt:           now,
		PortfolioRevision:     revision,
		Provider:              "deepseek",
		Model:                 model,
		Methodology:           aiMethodology,
		RiskLevel:             enumOr(output.RiskLevel, []string{"low", "medium", "high"}, "medium"),
		Confidence:            enumOr(output.Confidence, []string{"low", "medium", "high"}, "low"),
		Summary:               strings.TrimSpace(output.Summary),
		PortfolioObservations: cleanStrings(output.PortfolioObservations, 8),
		Limitations:           cleanStrings(output.Limitations, 8),
		Items:                 []domain.PortfolioAIItem{},
		Disclaimer:            "AI 复核仅是决策辅助；参考金额未计税费、滑点、整手、流动性和个人现金需求，不会自动执行交易。",
	}
	byID := make(map[string]domain.PortfolioAdviceItem, len(advice.Items))
	for _, item := range advice.Items {
		byID[item.InvestmentID] = item
	}
	seen := make(map[string]struct{}, len(output.Items))
	evidence := map[string]aiEvidence{}
	if len(evidenceByHolding) > 0 && evidenceByHolding[0] != nil {
		evidence = evidenceByHolding[0]
	}
	for _, generated := range output.Items {
		base, found := byID[strings.TrimSpace(generated.InvestmentID)]
		if !found {
			continue
		}
		if _, duplicate := seen[base.InvestmentID]; duplicate {
			continue
		}
		seen[base.InvestmentID] = struct{}{}
		action := enumOr(generated.Action, []string{"research", "add", "hold", "pause", "reduce", "exit"}, "research")
		dimensions := validatedQualityDimensions(generated.Dimensions, evidence[base.InvestmentID])
		if base.AssetType != "stock" {
			dimensions = []domain.QualityDimension{}
		}
		rating := qualityRating(base.AssetType, dimensions)
		thesis := thesisFromRating(rating)
		missing := reconcileMissingEvidence(generated.MissingEvidence, dimensions)
		// The model may explain or strengthen a deterministic guard, but it must
		// not weaken concentration and high-valuation controls.
		if base.Action == "reduce" && action != "exit" {
			action = "reduce"
		}
		if base.Action == "watch" && base.Valuation != nil && base.Valuation.Zone == "high" {
			action = "pause"
		}
		if action == "add" && (rating != "A" || len(missing) > 0 || base.IndustryWeight > advice.Methodology.IndustryHardLimit) {
			action = "research"
		}
		if action == "exit" && thesis != "broken" {
			action = enumOr(base.Action, []string{"research", "hold", "reduce"}, "research")
		}
		valuationZone := "unknown"
		if base.Valuation != nil {
			valuationZone = base.Valuation.Zone
		}
		result.Items = append(result.Items, domain.PortfolioAIItem{
			InvestmentID:    base.InvestmentID,
			Code:            base.Code,
			Name:            base.Name,
			Action:          action,
			ActionLabel:     aiActionLabel(action),
			ThesisStatus:    thesis,
			QualityRating:   rating,
			QualitySummary:  qualitySummaryWithDimensions(rating, generated.QualitySummary, dimensions),
			Dimensions:      dimensions,
			Confidence:      enumOr(generated.Confidence, []string{"low", "medium", "high"}, "low"),
			ActualWeight:    base.ActualWeight,
			TargetWeight:    base.TargetWeight,
			Industry:        base.Industry,
			IndustryWeight:  base.IndustryWeight,
			ValuationZone:   valuationZone,
			ReferenceValue:  base.ReferenceAdjustmentValue,
			Rationale:       cleanStrings(generated.Rationale, 4),
			MissingEvidence: missing,
			ReviewTrigger:   strings.TrimSpace(generated.ReviewTrigger),
		})
	}
	for _, base := range advice.Items {
		if _, found := seen[base.InvestmentID]; found {
			continue
		}
		rating := "C"
		thesis := "uncertain"
		missing := []string{"模型未返回该标的的完整证据复核"}
		if base.AssetType != "stock" {
			rating, thesis = "N", "not_applicable"
			missing = []string{"当前质地评级仅适用于股票"}
		}
		valuationZone := "unknown"
		if base.Valuation != nil {
			valuationZone = base.Valuation.Zone
		}
		result.Items = append(result.Items, domain.PortfolioAIItem{
			InvestmentID: base.InvestmentID, Code: base.Code, Name: base.Name,
			Action: "research", ActionLabel: aiActionLabel("research"), ThesisStatus: thesis,
			QualityRating: rating, QualitySummary: qualitySummary(rating, ""), Dimensions: defaultQualityDimensions(base.AssetType),
			Confidence: "low", ActualWeight: base.ActualWeight, TargetWeight: base.TargetWeight,
			Industry: base.Industry, IndustryWeight: base.IndustryWeight, ValuationZone: valuationZone,
			ReferenceValue: base.ReferenceAdjustmentValue, MissingEvidence: missing,
			ReviewTrigger: "下一次每日复核或补齐法定报告证据后复核",
		})
	}
	sort.SliceStable(result.Items, func(i, j int) bool {
		return aiActionPriority(result.Items[i].Action) < aiActionPriority(result.Items[j].Action)
	})
	return result, nil
}

func enumOr(value string, allowed []string, fallback string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	return fallback
}

func cleanStrings(values []string, limit int) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			result = append(result, value)
			if len(result) == limit {
				break
			}
		}
	}
	return result
}

func reconcileMissingEvidence(generated []string, dimensions []domain.QualityDimension) []string {
	if len(dimensions) == 0 {
		return cleanStrings(generated, 8)
	}
	result := make([]string, 0, 8)
	hasSpecific := map[string]bool{}
	for _, value := range cleanStrings(generated, 8) {
		key := missingEvidenceDimension(value)
		if key != "" && !strings.ContainsAny(value, "：:") {
			continue
		}
		if key != "" {
			hasSpecific[key] = true
		}
		result = append(result, value)
	}
	for _, dimension := range dimensions {
		if dimension.Status != "uncertain" || hasSpecific[dimension.Key] {
			continue
		}
		result = append(result, actionableDimensionGap(dimension))
		if len(result) == 8 {
			break
		}
	}
	return cleanStrings(result, 8)
}

func missingEvidenceDimension(value string) string {
	switch {
	case strings.Contains(value, "竞争地位") || strings.Contains(value, "护城河"):
		return "competitive_position"
	case strings.Contains(value, "增长来源") || strings.Contains(value, "可信预测"):
		return "growth_engine"
	case strings.Contains(value, "大股东") || strings.Contains(value, "资本配置") || strings.Contains(value, "股东质量"):
		return "shareholder_quality"
	default:
		return ""
	}
}

func actionableDimensionGap(dimension domain.QualityDimension) string {
	distinct := map[string]struct{}{}
	for _, evidence := range dimension.Evidence {
		if evidence.SourceID != "" {
			distinct[evidence.SourceID] = struct{}{}
		}
	}
	if len(dimension.Evidence) > 0 {
		switch dimension.Key {
		case "competitive_position":
			return "竞争地位：已有财务与主营构成线索，仍缺市场份额、品牌份额或行业排名等独立证据"
		case "growth_engine":
			return "增长来源：已有多期增长与主营构成，仍缺订单、渠道、产品结构或产能的前瞻证据"
		case "shareholder_quality":
			return "股东与资本配置：已有分红、质押或股东变动记录，仍需年报治理、关联交易及并购配置原文复核"
		}
		if len(distinct) < 2 {
			return dimension.Label + "：已有线索，仍需独立来源交叉验证"
		}
		return dimension.Label + "：已有多条线索，但结论仍待原文核验"
	}
	switch dimension.Key {
	case "competitive_position":
		return "竞争地位：缺少市场份额、客户留存或行业排名等事实"
	case "growth_engine":
		return "增长来源：缺少订单、产能或产品结构等可核验依据"
	case "shareholder_quality":
		return "股东与资本配置：缺少分红、回购、并购或关联交易的连续记录"
	default:
		return dimension.Label + "：缺少可交叉验证的事实"
	}
}

var qualityDimensionLabels = map[string]string{
	"competitive_position": "竞争地位",
	"growth_engine":        "增长来源",
	"shareholder_quality":  "股东与资本配置",
}

func validatedQualityDimensions(generated []aiModelDimension, evidence aiEvidence) []domain.QualityDimension {
	sources := make(map[string]aiEvidenceSource, len(evidence.Sources))
	for _, source := range evidence.Sources {
		if source.ID != "" {
			sources[source.ID] = source
		}
	}
	byKey := make(map[string]aiModelDimension, len(generated))
	for _, dimension := range generated {
		key := strings.ToLower(strings.TrimSpace(dimension.Key))
		if _, valid := qualityDimensionLabels[key]; valid {
			byKey[key] = dimension
		}
	}
	result := make([]domain.QualityDimension, 0, 3)
	for _, key := range []string{"competitive_position", "growth_engine", "shareholder_quality"} {
		modelDimension := byKey[key]
		validated := make([]domain.QualityEvidence, 0, len(modelDimension.Evidence))
		distinct := make(map[string]struct{})
		for _, claim := range modelDimension.Evidence {
			source, found := sources[strings.TrimSpace(claim.SourceID)]
			fact := strings.TrimSpace(claim.Fact)
			if !found || fact == "" {
				continue
			}
			page := claim.Page
			if page < 1 || (source.Excerpt != "" && !strings.Contains(source.Excerpt, fmt.Sprintf("[PAGE %d]", page))) {
				page = 0
			}
			validated = append(validated, domain.QualityEvidence{
				Fact: fact, Direction: enumOr(claim.Direction, []string{"positive", "negative", "neutral"}, "neutral"),
				SourceID: source.ID, SourceType: source.Type, SourceTitle: source.Title,
				SourceURL: source.URL, SourceDate: source.Date, Page: page,
			})
			distinct[source.ID] = struct{}{}
			if len(validated) == 6 {
				break
			}
		}
		validated = appendStructuredQualityEvidence(key, validated, sources)
		for _, item := range validated {
			distinct[item.SourceID] = struct{}{}
		}
		status := enumOr(modelDimension.Status, []string{"supported", "uncertain", "broken"}, "uncertain")
		if status != "uncertain" && (len(validated) < 2 || len(distinct) < 2) {
			status = "uncertain"
		}
		summary := strings.TrimSpace(modelDimension.Summary)
		if summary == "" {
			summary = "证据尚不足，等待定期报告与多期指标交叉验证。"
		}
		result = append(result, domain.QualityDimension{
			Key: key, Label: qualityDimensionLabels[key], Status: status, Summary: summary, Evidence: validated,
		})
	}
	return result
}

// appendStructuredQualityEvidence makes verified Tushare records visible even
// when the model conservatively omits them from its citations. It deliberately
// keeps every direction neutral and never upgrades a dimension's status; only
// the model's evidence-backed conclusion can do that.
func appendStructuredQualityEvidence(key string, existing []domain.QualityEvidence, sources map[string]aiEvidenceSource) []domain.QualityEvidence {
	wanted := map[string]bool{}
	switch key {
	case "competitive_position", "growth_engine":
		wanted["business_composition"] = true
	case "shareholder_quality":
		wanted["dividend"] = true
		wanted["pledge"] = true
		wanted["holder_trade"] = true
	}
	if len(wanted) == 0 || len(existing) >= 6 {
		return existing
	}
	seen := make(map[string]struct{}, len(existing))
	for _, evidence := range existing {
		seen[evidence.SourceID] = struct{}{}
	}
	ids := make([]string, 0, len(sources))
	for id, source := range sources {
		if wanted[source.Type] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if _, exists := seen[id]; exists {
			continue
		}
		source := sources[id]
		fact := structuredQualityFact(source)
		if fact == "" {
			continue
		}
		existing = append(existing, domain.QualityEvidence{
			Fact: fact, Direction: "neutral", SourceID: source.ID, SourceType: source.Type,
			SourceTitle: source.Title, SourceURL: source.URL, SourceDate: source.Date,
		})
		seen[id] = struct{}{}
		if len(existing) == 6 {
			break
		}
	}
	return existing
}

func structuredQualityFact(source aiEvidenceSource) string {
	data, ok := source.Data.(map[string]any)
	if !ok {
		return ""
	}
	switch source.Type {
	case "business_composition":
		period := stringFromAny(data["period"])
		items := mapSliceFromAny(data["items"])
		names := make([]string, 0, 3)
		for _, item := range items {
			name := strings.TrimSpace(stringFromAny(item["bz_item"]))
			if name == "" || name == "产品" || strings.Contains(name, "调整") || strings.Contains(name, "其他业务") {
				continue
			}
			names = append(names, name)
			if len(names) == 3 {
				break
			}
		}
		if period == "" || len(names) == 0 {
			return ""
		}
		return fmt.Sprintf("%s 主营业务构成披露的主要项目包括%s", period, strings.Join(names, "、"))
	case "dividend":
		period := stringFromAny(data["end_date"])
		cash, cashOK := floatFromAny(data["cash_div_tax"])
		if period == "" || !cashOK {
			return ""
		}
		stage := strings.TrimSpace(stringFromAny(data["div_proc"]))
		if stage != "" {
			stage = "（" + stage + "）"
		}
		return fmt.Sprintf("%s 分红方案%s：每股税前现金分红 %.4g 元", period, stage, cash)
	case "pledge":
		date := stringFromAny(data["end_date"])
		ratio, ratioOK := floatFromAny(data["pledge_ratio"])
		count, countOK := floatFromAny(data["pledge_count"])
		if date == "" || !ratioOK {
			return ""
		}
		if countOK {
			return fmt.Sprintf("截至 %s，股权质押比例 %.4g%%，质押记录 %.0f 笔", date, ratio, count)
		}
		return fmt.Sprintf("截至 %s，股权质押比例 %.4g%%", date, ratio)
	case "holder_trade":
		date := stringFromAny(data["ann_date"])
		holder := strings.TrimSpace(stringFromAny(data["holder_name"]))
		if date == "" || holder == "" {
			return ""
		}
		direction := map[string]string{"IN": "增持", "DE": "减持"}[strings.ToUpper(stringFromAny(data["in_de"]))]
		if direction == "" {
			direction = "持股变动"
		}
		if ratio, ok := floatFromAny(data["change_ratio"]); ok {
			return fmt.Sprintf("%s 公告显示%s%s，变动占流通股 %.4g%%", date, holder, direction, ratio)
		}
		return fmt.Sprintf("%s 公告显示%s%s", date, holder, direction)
	default:
		return ""
	}
}

func stringFromAny(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func floatFromAny(value any) (float64, bool) {
	if value == nil {
		return 0, false
	}
	number, err := strconv.ParseFloat(fmt.Sprint(value), 64)
	return number, err == nil
}

func mapSliceFromAny(value any) []map[string]any {
	if typed, ok := value.([]map[string]any); ok {
		return typed
	}
	values, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]map[string]any, 0, len(values))
	for _, value := range values {
		if item, ok := value.(map[string]any); ok {
			result = append(result, item)
		}
	}
	return result
}

func defaultQualityDimensions(assetType string) []domain.QualityDimension {
	if assetType != "stock" {
		return []domain.QualityDimension{}
	}
	result := make([]domain.QualityDimension, 0, 3)
	for _, key := range []string{"competitive_position", "growth_engine", "shareholder_quality"} {
		result = append(result, domain.QualityDimension{
			Key: key, Label: qualityDimensionLabels[key], Status: "uncertain",
			Summary: "证据尚不足，等待定期报告与多期指标交叉验证。", Evidence: []domain.QualityEvidence{},
		})
	}
	return result
}

func qualityRating(assetType string, dimensions []domain.QualityDimension) string {
	if assetType != "stock" {
		return "N"
	}
	supported := 0
	for _, dimension := range dimensions {
		if dimension.Status == "broken" {
			return "D"
		}
		if dimension.Status == "supported" {
			supported++
		}
	}
	switch supported {
	case 3:
		return "A"
	case 2:
		return "B"
	default:
		return "C"
	}
}

func thesisFromRating(rating string) string {
	switch rating {
	case "A":
		return "supported"
	case "D":
		return "broken"
	case "N":
		return "not_applicable"
	default:
		return "uncertain"
	}
}

func qualitySummary(rating, generated string) string {
	if text := strings.TrimSpace(generated); text != "" && !strings.ContainsAny(text, "估值仓位高估低估超配低配") {
		return text
	}
	switch rating {
	case "A":
		return "三项质地维度均已由多来源证据支持。"
	case "B":
		return "多数质地维度已有证据，仍有一项需要补证。"
	case "D":
		return "至少一项核心投资逻辑存在多来源破坏证据。"
	case "N":
		return "非股票资产不适用公司质地评级。"
	default:
		return "公司质地证据尚未完成多来源结构化验证。"
	}
}

func qualitySummaryWithDimensions(rating, generated string, dimensions []domain.QualityDimension) string {
	if rating == "C" && len(dimensions) == 3 {
		allHaveMultipleFacts := true
		for _, dimension := range dimensions {
			if len(dimension.Evidence) < 2 {
				allHaveMultipleFacts = false
				break
			}
		}
		generic := strings.Contains(generated, "尚未完成多来源") ||
			strings.Contains(generated, "缺乏护城河和治理的直接证据") ||
			strings.TrimSpace(generated) == ""
		if allHaveMultipleFacts && generic {
			return "三项均已取得多期结构化事实；当前仍需年报原文或独立行业证据确认质地结论。"
		}
	}
	return qualitySummary(rating, generated)
}

func aiActionLabel(action string) string {
	switch action {
	case "add":
		return "分批加仓"
	case "hold":
		return "持有"
	case "pause":
		return "暂停加仓"
	case "reduce":
		return "再平衡减仓"
	case "exit":
		return "退出复核"
	default:
		return "研究候选"
	}
}

func aiActionPriority(action string) int {
	switch action {
	case "exit":
		return 0
	case "reduce":
		return 1
	case "pause":
		return 2
	case "add":
		return 3
	case "research":
		return 4
	default:
		return 5
	}
}
