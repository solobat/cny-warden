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
)

//go:embed prompts/zhangxinmin_financial_report.md
var zhangXinminFinancialReportPrompt string

const (
	reportAnalysisMethodology = "analyze-zhangxinmin-financial-report"
	reportAnalysisVersion     = "v3-attribution-and-scope-guards"
)

type reportAnalysisInput struct {
	AsOf     time.Time            `json:"asOf"`
	Code     string               `json:"code"`
	Name     string               `json:"name"`
	Report   domain.CompanyReport `json:"report"`
	Sources  []aiEvidenceSource   `json:"sources"`
	Warnings []string             `json:"warnings"`
}

type reportModelEvidence struct {
	SourceID string `json:"sourceId"`
	Fact     string `json:"fact"`
	Page     int    `json:"page"`
}

type reportModelSection struct {
	Key      string                `json:"key"`
	Status   string                `json:"status"`
	Summary  string                `json:"summary"`
	Evidence []reportModelEvidence `json:"evidence"`
}

type reportModelFlag struct {
	Severity    string                `json:"severity"`
	Title       string                `json:"title"`
	Explanation string                `json:"explanation"`
	Evidence    []reportModelEvidence `json:"evidence"`
}

type reportModelOutput struct {
	OverallDirection string                      `json:"overallDirection"`
	Confidence       string                      `json:"confidence"`
	ExecutiveSummary string                      `json:"executiveSummary"`
	Scope            domain.FinancialReportScope `json:"scope"`
	Sections         []reportModelSection        `json:"sections"`
	RedFlags         []reportModelFlag           `json:"redFlags"`
	Questions        []string                    `json:"questions"`
	Limitations      []string                    `json:"limitations"`
}

var reportSectionLabels = map[string]string{
	"strategy_resource_allocation": "战略与资源配置",
	"operating_asset_quality":      "经营资产质量",
	"profit_quality":               "利润质量",
	"cash_flow_quality":            "现金流量质量",
	"capital_structure_risk":       "资本结构与风险",
	"group_structure_governance":   "集团结构与治理",
	"outlook":                      "前景与待验证事项",
}

var reportSectionOrder = []string{
	"strategy_resource_allocation", "operating_asset_quality", "profit_quality",
	"cash_flow_quality", "capital_structure_risk", "group_structure_governance", "outlook",
}

func (s *Service) LatestFinancialReportAnalysis(ctx context.Context, code string) (domain.FinancialReportAnalysis, bool, error) {
	report, _, err := s.latestFullReport(ctx, code)
	if err != nil {
		return domain.FinancialReportAnalysis{}, false, err
	}
	return s.loadFinancialReportAnalysis(ctx, report, true)
}

func (s *Service) FinancialReportAnalysis(ctx context.Context, code string, force bool) (domain.FinancialReportAnalysis, error) {
	if !s.deepseek.Enabled() {
		return domain.FinancialReportAnalysis{}, errors.New("DeepSeek API 未配置")
	}
	s.reportAIMu.Lock()
	defer s.reportAIMu.Unlock()

	report, staleReports, err := s.latestFullReport(ctx, code)
	if err != nil {
		return domain.FinancialReportAnalysis{}, err
	}
	if !force {
		if cached, found, cacheErr := s.loadFinancialReportAnalysis(ctx, report, false); cacheErr == nil && found {
			return cached, nil
		}
	}
	excerpt, err := s.reportExcerpt(ctx, report)
	if err != nil {
		return domain.FinancialReportAnalysis{}, err
	}
	sources := []aiEvidenceSource{{
		ID: report.ID, Type: "periodic_report", Title: report.Title,
		URL: report.URL, Date: report.DisclosureDate, Excerpt: excerpt,
	}}
	warnings := []string{}
	if staleReports {
		warnings = append(warnings, "定期报告目录来自过期缓存")
	}
	if research, stale, researchErr := s.Research(ctx, report.Code, false); researchErr == nil {
		for _, metrics := range research.FinancialHistory {
			if len(sources) >= 10 {
				break
			}
			sources = append(sources, aiEvidenceSource{
				ID: "metric:" + report.Code + ":" + metrics.ReportDate, Type: "financial_metric",
				Title: "Tushare 财务指标 " + metrics.ReportDate, Date: metrics.ReportDate, Data: metrics,
			})
		}
		if stale {
			warnings = append(warnings, "多期财务指标来自过期缓存")
		}
	} else {
		warnings = append(warnings, "多期财务指标不可用："+researchErr.Error())
	}
	input := reportAnalysisInput{
		AsOf: time.Now(), Code: report.Code, Name: report.Name, Report: report,
		Sources: sources, Warnings: warnings,
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return domain.FinancialReportAnalysis{}, err
	}
	content, model, usage, err := s.deepseek.AnalyzeJSON(
		ctx, zhangXinminFinancialReportPrompt,
		"请使用张新民战略与财务质量框架解读下面最近一期法定报告，并只返回非空 JSON：", payload,
	)
	if err != nil {
		if stale, found, cacheErr := s.loadFinancialReportAnalysis(ctx, report, true); cacheErr == nil && found {
			stale.Stale = true
			stale.Limitations = append(stale.Limitations, "DeepSeek 刷新失败，显示上次缓存："+err.Error())
			return stale, nil
		}
		return domain.FinancialReportAnalysis{}, err
	}
	analysis, err := normalizeFinancialReportOutput(content, input, model, time.Now())
	if err != nil {
		return domain.FinancialReportAnalysis{}, err
	}
	analysis.Usage = domain.PortfolioAIUsage{
		PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens,
	}
	encoded, marshalErr := json.Marshal(analysis)
	if marshalErr == nil {
		marshalErr = s.store.PutCache(ctx, reportAnalysisKey(report), "deepseek_report_analysis", encoded, s.cfg.ReportAnalysisTTL)
	}
	if marshalErr != nil {
		s.logger.Warn("save financial report analysis failed", "code", report.Code, "error", marshalErr)
	}
	return analysis, nil
}

func (s *Service) latestFullReport(ctx context.Context, code string) (domain.CompanyReport, bool, error) {
	reports, stale, err := s.Reports(ctx, code, 16, false)
	if err != nil {
		return domain.CompanyReport{}, false, err
	}
	for _, report := range reports {
		if !report.IsSummary {
			return report, stale, nil
		}
	}
	return domain.CompanyReport{}, stale, errors.New("没有找到可解读的完整定期报告")
}

func reportAnalysisKey(report domain.CompanyReport) string {
	return "report-analysis:" + reportAnalysisMethodology + ":" + reportAnalysisVersion + ":" + report.ID
}

func (s *Service) loadFinancialReportAnalysis(ctx context.Context, report domain.CompanyReport, allowExpired bool) (domain.FinancialReportAnalysis, bool, error) {
	payload, found, expired, err := s.store.GetCache(ctx, reportAnalysisKey(report), allowExpired)
	if err != nil || !found {
		return domain.FinancialReportAnalysis{}, false, err
	}
	var analysis domain.FinancialReportAnalysis
	if err := json.Unmarshal(payload, &analysis); err != nil {
		return domain.FinancialReportAnalysis{}, false, err
	}
	analysis.Cached = true
	analysis.Stale = expired
	return analysis, true, nil
}

func normalizeFinancialReportOutput(content []byte, input reportAnalysisInput, model string, now time.Time) (domain.FinancialReportAnalysis, error) {
	cleaned := strings.TrimSpace(string(content))
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)
	var output reportModelOutput
	if err := json.Unmarshal([]byte(cleaned), &output); err != nil {
		return domain.FinancialReportAnalysis{}, fmt.Errorf("DeepSeek 未返回有效财报 JSON: %w", err)
	}
	if strings.TrimSpace(output.ExecutiveSummary) == "" {
		return domain.FinancialReportAnalysis{}, errors.New("DeepSeek 财报解读缺少摘要")
	}
	sourceMap := make(map[string]aiEvidenceSource, len(input.Sources))
	for _, source := range input.Sources {
		sourceMap[source.ID] = source
	}
	byKey := make(map[string]reportModelSection, len(output.Sections))
	for _, section := range output.Sections {
		key := strings.TrimSpace(section.Key)
		if _, allowed := reportSectionLabels[key]; allowed {
			byKey[key] = section
		}
	}
	sections := make([]domain.FinancialReportSection, 0, len(reportSectionOrder))
	for _, key := range reportSectionOrder {
		generated := byKey[key]
		evidence := validatedReportEvidence(generated.Evidence, sourceMap)
		status := enumOr(generated.Status, []string{"positive", "neutral", "negative", "uncertain"}, "uncertain")
		if len(evidence) == 0 {
			status = "uncertain"
		}
		summary := strings.TrimSpace(generated.Summary)
		if summary == "" {
			summary = "当前报告材料不足以形成可靠结论。"
		}
		sections = append(sections, domain.FinancialReportSection{
			Key: key, Label: reportSectionLabels[key], Status: status, Summary: summary, Evidence: evidence,
		})
	}
	flags := make([]domain.FinancialReportFlag, 0, len(output.RedFlags))
	for _, generated := range output.RedFlags {
		evidence := validatedReportEvidence(generated.Evidence, sourceMap)
		if len(evidence) == 0 || strings.TrimSpace(generated.Title) == "" {
			continue
		}
		flags = append(flags, domain.FinancialReportFlag{
			Severity: enumOr(generated.Severity, []string{"low", "medium", "high"}, "low"),
			Title:    strings.TrimSpace(generated.Title), Explanation: strings.TrimSpace(generated.Explanation), Evidence: evidence,
		})
		if len(flags) == 8 {
			break
		}
	}
	limitations := cleanStrings(append(output.Limitations, input.Warnings...), 10)
	return domain.FinancialReportAnalysis{
		Code: input.Report.Code, Name: input.Report.Name, Report: input.Report,
		GeneratedAt: now, Provider: "deepseek", Model: model, Methodology: reportAnalysisMethodology,
		OverallDirection: enumOr(output.OverallDirection, []string{"improving", "stable", "weakening", "uncertain"}, "uncertain"),
		Confidence:       enumOr(output.Confidence, []string{"low", "medium", "high"}, "low"),
		ExecutiveSummary: strings.TrimSpace(output.ExecutiveSummary), Scope: normalizeReportScope(output.Scope),
		Sections: sections, RedFlags: flags, Questions: cleanStrings(output.Questions, 10), Limitations: limitations,
		Disclaimer: "本解读是财务报表阅读辅助，不构成估值、投资建议或自动交易指令；季度报告附注较少时应结合年度报告复核。",
	}, nil
}

func normalizeReportScope(scope domain.FinancialReportScope) domain.FinancialReportScope {
	scope.Period = strings.TrimSpace(scope.Period)
	scope.StatementBasis = enumOr(scope.StatementBasis, []string{"consolidated", "parent_and_consolidated", "unknown"}, "unknown")
	scope.AuditStatus = enumOr(scope.AuditStatus, []string{"audited", "reviewed", "unaudited", "unknown"}, "unknown")
	scope.ComparisonBasis = strings.TrimSpace(scope.ComparisonBasis)
	return scope
}

func validatedReportEvidence(generated []reportModelEvidence, sources map[string]aiEvidenceSource) []domain.FinancialReportEvidence {
	result := make([]domain.FinancialReportEvidence, 0, len(generated))
	for _, claim := range generated {
		source, found := sources[strings.TrimSpace(claim.SourceID)]
		fact := strings.TrimSpace(claim.Fact)
		if !found || fact == "" {
			continue
		}
		page := claim.Page
		if source.Type == "periodic_report" {
			if page < 1 || !strings.Contains(source.Excerpt, fmt.Sprintf("[PAGE %d]", page)) {
				continue
			}
		} else {
			page = 0
		}
		result = append(result, domain.FinancialReportEvidence{
			Fact: fact, SourceID: source.ID, SourceType: source.Type, SourceTitle: source.Title,
			SourceURL: source.URL, SourceDate: source.Date, Page: page,
		})
		if len(result) == 6 {
			break
		}
	}
	return result
}

func (s *Service) refreshMissingReportAnalyses(ctx context.Context) {
	s.reportBatchMu.Lock()
	defer s.reportBatchMu.Unlock()
	state, err := s.store.LoadPortfolio(ctx)
	if err != nil || !state.Initialized {
		return
	}
	holdings := make([]domain.PortfolioHolding, 0, len(state.Investments))
	for _, holding := range state.Investments {
		if holding.Type == "stock" {
			holdings = append(holdings, holding)
		}
	}
	sort.SliceStable(holdings, func(i, j int) bool {
		return holdingMarketValue(holdings[i]) > holdingMarketValue(holdings[j])
	})
	for _, holding := range holdings {
		select {
		case <-ctx.Done():
			return
		default:
		}
		analysisCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		_, analysisErr := s.FinancialReportAnalysis(analysisCtx, holding.Code, false)
		cancel()
		if analysisErr != nil {
			s.logger.Warn("background financial report analysis failed", "code", holding.Code, "error", analysisErr)
		} else {
			s.logger.Info("financial report analysis ready", "code", holding.Code)
		}
	}
}

func holdingMarketValue(holding domain.PortfolioHolding) float64 {
	if holding.CurrentPrice == nil {
		return 0
	}
	return holding.Amount * *holding.CurrentPrice
}
