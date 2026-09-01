package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func (s *Service) Reports(ctx context.Context, code string, limit int, force bool) ([]domain.CompanyReport, bool, error) {
	code = domain.NormalizeCode(code)
	if limit < 1 {
		limit = 12
	}
	if limit > 30 {
		limit = 30
	}
	// v2 corrects historical report-type classification where 半年度报告 was
	// matched as 年度报告, and refreshes affected cached directories once.
	key := "reports:v2:" + code
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var items []domain.CompanyReport
			if json.Unmarshal(payload, &items) == nil {
				return limitReports(items, limit), false, nil
			}
		}
	}
	items, err := s.cninfo.Reports(ctx, code, 30)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			var stale []domain.CompanyReport
			if json.Unmarshal(payload, &stale) == nil {
				return limitReports(stale, limit), true, nil
			}
		}
		return nil, false, err
	}
	if payload, marshalErr := json.Marshal(items); marshalErr == nil {
		_ = s.store.PutCache(ctx, key, "cninfo_periodic_reports", payload, s.cfg.ReportCacheTTL)
	}
	return limitReports(items, limit), false, nil
}

func limitReports(items []domain.CompanyReport, limit int) []domain.CompanyReport {
	if len(items) <= limit {
		return items
	}
	return items[:limit]
}

func (s *Service) reportExcerpt(ctx context.Context, report domain.CompanyReport) (string, error) {
	key := "report-text:" + report.ID
	if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
		return string(payload), nil
	}
	text, err := s.cninfo.ExtractReportText(ctx, report)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			return string(payload), nil
		}
		return "", err
	}
	excerpt := selectReportExcerpt(text, 22000)
	if excerpt == "" {
		return "", fmt.Errorf("%s 没有可用的重点章节文本", report.Title)
	}
	_ = s.store.PutCache(ctx, key, "cninfo_pdf_text", []byte(excerpt), s.cfg.ReportTextTTL)
	return excerpt, nil
}

func selectReportExcerpt(text string, maxRunes int) string {
	const pagePrefix = "[PAGE "
	keywords := []string{
		"核心竞争力", "主要业务", "经营情况讨论与分析", "管理层讨论与分析", "未来发展",
		"公司治理", "控股股东", "实际控制人", "关联交易", "利润分配", "现金流", "风险因素",
		"审计意见", "关键审计事项", "合并范围", "母公司", "资产负债表", "利润表", "现金流量表",
		"应收账款", "存货", "固定资产", "在建工程", "商誉", "资产减值", "研发投入", "短期借款",
		"长期借款", "受限资产", "担保", "分部信息", "非经常性损益",
	}
	pages := strings.Split(text, pagePrefix)
	type selectedPage struct {
		index int
		text  string
		score int
	}
	selected := make([]selectedPage, 0, len(pages))
	for index, body := range pages {
		if index == 0 || strings.TrimSpace(body) == "" {
			continue
		}
		page := pagePrefix + body
		score := 0
		for _, keyword := range keywords {
			score += strings.Count(page, keyword) * 3
		}
		if index <= 8 {
			score++
		}
		if score > 0 {
			selected = append(selected, selectedPage{index: index, text: page, score: score})
		}
	}
	if len(selected) == 0 {
		return truncateRunes(text, maxRunes)
	}
	sort.SliceStable(selected, func(i, j int) bool {
		if selected[i].score == selected[j].score {
			return selected[i].index < selected[j].index
		}
		return selected[i].score > selected[j].score
	})
	kept := make([]selectedPage, 0, len(selected))
	length := 0
	for _, page := range selected {
		pageLength := utf8.RuneCountInString(page.text)
		if length > 0 && length+pageLength > maxRunes {
			continue
		}
		kept = append(kept, page)
		length += pageLength
		if length >= maxRunes {
			break
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].index < kept[j].index })
	parts := make([]string, 0, len(kept))
	for _, page := range kept {
		parts = append(parts, strings.TrimSpace(page.text))
	}
	return truncateRunes(strings.Join(parts, "\n\n"), maxRunes)
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return strings.TrimSpace(value)
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:limit]))
}
