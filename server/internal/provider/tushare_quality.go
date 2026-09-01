package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

const (
	tushareMainBusinessURL = "https://tushare.pro/document/2?doc_id=81"
	tushareDividendURL     = "https://tushare.pro/document/2?doc_id=103"
	tusharePledgeURL       = "https://tushare.pro/document/2?doc_id=110"
	tushareHolderTradeURL  = "https://tushare.pro/document/2?doc_id=175"
)

// CompanyQualityEvidence collects factual company-quality inputs available at
// the 2,000-point Tushare tier. Each upstream failure is isolated so a missing
// permission never prevents the annual report and other evidence from running.
func (p *Tushare) CompanyQualityEvidence(ctx context.Context, code string) ([]domain.CompanyQualitySource, []string) {
	if !p.Enabled() {
		return nil, []string{"Tushare 未配置，公司质地扩展数据不可用"}
	}
	tsCode := toTSCode(code)
	type result struct {
		name string
		rows []map[string]any
		err  error
	}
	queries := []struct {
		name   string
		api    string
		params map[string]string
		fields string
	}{
		{
			name: "主营业务构成", api: "fina_mainbz", params: map[string]string{"ts_code": tsCode, "type": "P"},
			fields: "ts_code,end_date,bz_item,bz_code,bz_sales,bz_profit,bz_cost,curr_type",
		},
		{
			name: "分红送股", api: "dividend", params: map[string]string{"ts_code": tsCode},
			fields: "ts_code,end_date,ann_date,div_proc,stk_div,cash_div_tax,record_date,ex_date,pay_date,imp_ann_date",
		},
		{
			name: "股权质押", api: "pledge_stat", params: map[string]string{"ts_code": tsCode},
			fields: "ts_code,end_date,pledge_count,unrest_pledge,rest_pledge,total_share,pledge_ratio",
		},
		{
			name: "重要股东增减持", api: "stk_holdertrade", params: map[string]string{"ts_code": tsCode},
			fields: "ts_code,ann_date,holder_name,holder_type,in_de,change_vol,change_ratio,after_share,after_ratio,avg_price,begin_date,close_date",
		},
	}
	channel := make(chan result, len(queries))
	var wait sync.WaitGroup
	for _, query := range queries {
		wait.Add(1)
		go func(query struct {
			name   string
			api    string
			params map[string]string
			fields string
		}) {
			defer wait.Done()
			rows, err := p.query(ctx, query.api, query.params, query.fields)
			channel <- result{name: query.name, rows: rows, err: err}
		}(query)
	}
	wait.Wait()
	close(channel)

	byName := make(map[string][]map[string]any, len(queries))
	warnings := []string{}
	for item := range channel {
		if item.err != nil {
			warnings = append(warnings, item.name+"："+item.err.Error())
			continue
		}
		byName[item.name] = item.rows
	}
	sort.Strings(warnings)
	sources := make([]domain.CompanyQualitySource, 0, 16)
	sources = append(sources, mainBusinessSources(code, byName["主营业务构成"])...)
	sources = append(sources, dividendSources(code, byName["分红送股"])...)
	sources = append(sources, pledgeSources(code, byName["股权质押"])...)
	sources = append(sources, holderTradeSources(code, byName["重要股东增减持"])...)
	return sources, warnings
}

func mainBusinessSources(code string, rows []map[string]any) []domain.CompanyQualitySource {
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := stringValue(rows[i]["end_date"]), stringValue(rows[j]["end_date"])
		if left == right {
			return pointerNumber(numberPtr(rows[i]["bz_sales"])) > pointerNumber(numberPtr(rows[j]["bz_sales"]))
		}
		return left > right
	})
	periods := map[string][]map[string]any{}
	order := []string{}
	for _, row := range rows {
		period := stringValue(row["end_date"])
		if period == "" {
			continue
		}
		if _, exists := periods[period]; !exists {
			if len(order) == 2 {
				continue
			}
			order = append(order, period)
		}
		if len(periods[period]) < 16 {
			periods[period] = append(periods[period], compactRow(row,
				"bz_item", "bz_code", "bz_sales", "bz_profit", "bz_cost", "curr_type"))
		}
	}
	result := make([]domain.CompanyQualitySource, 0, len(order))
	for _, period := range order {
		result = append(result, domain.CompanyQualitySource{
			ID: "quality:mainbz:" + normalizeCode(code) + ":" + period, Type: "business_composition",
			Title: "Tushare 主营业务构成 " + period, Date: period, URL: tushareMainBusinessURL, Source: "Tushare fina_mainbz",
			Data: map[string]any{"period": period, "items": periods[period]},
		})
	}
	return result
}

func dividendSources(code string, rows []map[string]any) []domain.CompanyQualitySource {
	sort.SliceStable(rows, func(i, j int) bool {
		return dividendDate(rows[i]) > dividendDate(rows[j])
	})
	result := []domain.CompanyQualitySource{}
	seen := map[string]struct{}{}
	for _, row := range rows {
		period := stringValue(row["end_date"])
		if period == "" {
			continue
		}
		// Proposal, shareholder approval and implementation are stages of the
		// same distribution, not independent evidence. Keep only the latest
		// stage for each reporting period.
		if _, exists := seen[period]; exists {
			continue
		}
		seen[period] = struct{}{}
		date := dividendDate(row)
		result = append(result, domain.CompanyQualitySource{
			ID: "quality:dividend:" + normalizeCode(code) + ":" + period + ":" + fmt.Sprint(len(result)), Type: "dividend",
			Title: "Tushare 分红记录 " + period + "（" + firstNonEmpty(stringValue(row["div_proc"]), "状态未知") + "）",
			Date:  date, URL: tushareDividendURL, Source: "Tushare dividend",
			Data: compactRow(row, "end_date", "ann_date", "div_proc", "stk_div", "cash_div_tax", "record_date", "ex_date", "pay_date", "imp_ann_date"),
		})
		if len(result) == 5 {
			break
		}
	}
	return result
}

func pledgeSources(code string, rows []map[string]any) []domain.CompanyQualitySource {
	sort.SliceStable(rows, func(i, j int) bool {
		return stringValue(rows[i]["end_date"]) > stringValue(rows[j]["end_date"])
	})
	indices := []int{0, 26, 52}
	result := []domain.CompanyQualitySource{}
	seen := map[string]struct{}{}
	for _, index := range indices {
		if index >= len(rows) {
			continue
		}
		row := rows[index]
		date := stringValue(row["end_date"])
		if date == "" {
			continue
		}
		if _, exists := seen[date]; exists {
			continue
		}
		seen[date] = struct{}{}
		result = append(result, domain.CompanyQualitySource{
			ID: "quality:pledge:" + normalizeCode(code) + ":" + date, Type: "pledge",
			Title: "Tushare 股权质押统计 " + date, Date: date, URL: tusharePledgeURL, Source: "Tushare pledge_stat",
			Data: compactRow(row, "end_date", "pledge_count", "unrest_pledge", "rest_pledge", "total_share", "pledge_ratio"),
		})
	}
	return result
}

func holderTradeSources(code string, rows []map[string]any) []domain.CompanyQualitySource {
	sort.SliceStable(rows, func(i, j int) bool {
		return stringValue(rows[i]["ann_date"]) > stringValue(rows[j]["ann_date"])
	})
	result := []domain.CompanyQualitySource{}
	for _, row := range rows {
		date := stringValue(row["ann_date"])
		name := strings.TrimSpace(stringValue(row["holder_name"]))
		if date == "" || name == "" {
			continue
		}
		direction := map[string]string{"IN": "增持", "DE": "减持"}[strings.ToUpper(stringValue(row["in_de"]))]
		if direction == "" {
			direction = "变动"
		}
		result = append(result, domain.CompanyQualitySource{
			ID: fmt.Sprintf("quality:holder-trade:%s:%s:%d", normalizeCode(code), date, len(result)), Type: "holder_trade",
			Title: "Tushare 重要股东" + direction + "：" + name, Date: date, URL: tushareHolderTradeURL, Source: "Tushare stk_holdertrade",
			Data: compactRow(row, "ann_date", "holder_name", "holder_type", "in_de", "change_vol", "change_ratio", "after_share", "after_ratio", "avg_price", "begin_date", "close_date"),
		})
		if len(result) == 6 {
			break
		}
	}
	return result
}

func compactRow(row map[string]any, fields ...string) map[string]any {
	result := make(map[string]any, len(fields))
	for _, field := range fields {
		if value, exists := row[field]; exists && value != nil && strings.TrimSpace(fmt.Sprint(value)) != "" {
			result[field] = value
		}
	}
	return result
}

func dividendDate(row map[string]any) string {
	return firstNonEmpty(stringValue(row["imp_ann_date"]), stringValue(row["ann_date"]), stringValue(row["end_date"]))
}
