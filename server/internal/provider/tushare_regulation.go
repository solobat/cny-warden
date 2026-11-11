package provider

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

// These are reported events, never inferred trading bans or countdowns.
func (p *Tushare) populateMarketRegulation(ctx context.Context, universe *domain.MarketUniverse) {
	end, err := time.Parse("20060102", universe.TradeDate)
	if err != nil {
		return
	}
	since := end.AddDate(0, 0, -30).Format("20060102")
	checked := time.Now()
	events := map[string][]domain.MarketRegulationEvent{}
	warnings := []string{}
	for _, source := range []struct{ api, fields, label, doc string }{
		{"stk_shock", "ts_code,trade_date,reason,period", "异常波动公告", "451"},
		{"stk_high_shock", "ts_code,trade_date,reason,period", "严重异常波动公告", "452"},
		{"stk_alert", "ts_code,start_date,end_date,type", "交易所重点提示", "453"},
		{"suspend_d", "ts_code,trade_date,suspend_timing,suspend_type", "停复牌记录", "214"},
	} {
		params := map[string]string{"start_date": since, "end_date": universe.TradeDate}
		cap := 1000
		if source.api == "suspend_d" {
			params = map[string]string{"trade_date": universe.TradeDate}
			cap = 5000
		}
		rows, fetchErr := p.query(ctx, source.api, params, source.fields)
		if fetchErr != nil {
			warnings = append(warnings, source.label+"未获取（接口权限或请求失败），不可据此判断无记录")
			continue
		}
		if len(rows) >= cap {
			warnings = append(warnings, source.label+"达到接口条数上限，记录可能不完整")
		}
		for _, row := range rows {
			event, ok := regulationEvent(source.api, source.doc, row, since, universe.TradeDate)
			if ok {
				code := stringValue(row["ts_code"])
				events[code] = append(events[code], event)
			}
		}
	}
	for i := range universe.Items {
		stock := &universe.Items[i]
		items := events[stock.TSCode]
		if items == nil {
			items = []domain.MarketRegulationEvent{}
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Date > items[j].Date })
		stock.Regulation = &domain.MarketRegulation{AsOf: universe.TradeDate, Since: since, CheckedAt: checked, Events: items, Warnings: warnings}
	}
}

func regulationDate(value any) string {
	text := strings.ReplaceAll(strings.TrimSpace(stringValue(value)), "-", "")
	if _, err := time.Parse("20060102", text); err != nil {
		return ""
	}
	return text
}
func regulationEvent(api, doc string, row map[string]any, since, asOf string) (domain.MarketRegulationEvent, bool) {
	event := domain.MarketRegulationEvent{Kind: api, Date: regulationDate(row["trade_date"]), Reason: stringValue(row["reason"]), Period: stringValue(row["period"]), SourceURL: "https://tushare.pro/document/2?doc_id=" + doc}
	if api == "stk_alert" {
		event.Date = regulationDate(row["start_date"])
		event.EndDate = regulationDate(row["end_date"])
		event.Reason = stringValue(row["type"])
	}
	if api == "suspend_d" {
		switch stringValue(row["suspend_type"]) {
		case "S":
			event.Reason = "停牌"
		case "R":
			event.Reason = "复牌"
		default:
			return event, false
		}
		event.Period = stringValue(row["suspend_timing"])
		if event.Date != asOf {
			return event, false
		}
	}
	return event, event.Date != "" && event.Date >= since && event.Date <= asOf && stringValue(row["ts_code"]) != ""
}
