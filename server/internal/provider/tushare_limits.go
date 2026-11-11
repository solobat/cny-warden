package provider

import (
	"context"
	"errors"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

const marketDailyFields = "ts_code,trade_date,close,high,low,pre_close,pct_chg,amount"

// Use exchange sessions, not calendar days or a stock's last three traded days.
func (p *Tushare) populateMarketLimits(ctx context.Context, universe *domain.MarketUniverse, latest []map[string]any) {
	end, err := time.Parse("20060102", universe.TradeDate)
	if err != nil {
		return
	}
	calendar, _ := p.query(ctx, "trade_cal", map[string]string{"exchange": "SSE", "is_open": "1", "start_date": end.AddDate(0, 0, -30).Format("20060102"), "end_date": universe.TradeDate}, "cal_date,is_open")
	dates := []string{universe.TradeDate}
	seen := map[string]bool{universe.TradeDate: true}
	for _, row := range calendar {
		date := stringValue(row["cal_date"])
		if date != "" && date < universe.TradeDate && !seen[date] && stringValue(row["is_open"]) == "1" {
			dates = append(dates, date)
			seen[date] = true
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	if len(dates) > 3 {
		dates = dates[:3]
	}
	for _, date := range dates {
		daily := latest
		if date != universe.TradeDate {
			daily, _ = p.query(ctx, "daily", map[string]string{"trade_date": date}, marketDailyFields)
		}
		// stk_limit includes funds; paginate so later stock codes are not silently lost.
		limits := []map[string]any{}
		for offset := 0; ; offset += 5000 {
			rows, queryErr := p.query(ctx, "stk_limit", map[string]string{"trade_date": date, "limit": "5000", "offset": strconv.Itoa(offset)}, "ts_code,trade_date,pre_close,up_limit,down_limit")
			if queryErr != nil {
				break
			}
			limits = append(limits, rows...)
			if len(rows) < 5000 {
				break
			}
		}
		quotes, bounds := rowsByString(daily, "ts_code"), rowsByString(limits, "ts_code")
		for i := range universe.Items {
			stock := &universe.Items[i]
			stock.LimitHistory = append(stock.LimitHistory, marketLimitDay(date, quotes[stock.TSCode], bounds[stock.TSCode]))
		}
	}
}

func marketLimitDay(date string, quote, limit map[string]any) domain.MarketLimitDay {
	day := domain.MarketLimitDay{TradeDate: date, Status: "unknown"}
	// Never combine quotes or limits from different sessions.
	if stringValue(limit["trade_date"]) == date {
		day.UpLimit = positiveLimit(limit["up_limit"])
		day.DownLimit = positiveLimit(limit["down_limit"])
		if previous := positiveLimit(limit["pre_close"]); previous != nil {
			if day.UpLimit != nil {
				value := (*day.UpLimit / *previous - 1) * 100
				day.UpPercent = &value
			}
			if day.DownLimit != nil {
				value := (*day.DownLimit / *previous - 1) * 100
				day.DownPercent = &value
			}
		}
	}
	if stringValue(quote["trade_date"]) != date {
		return day
	}
	day.ChangePercent = numberPtr(quote["pct_chg"])
	close, high, low := positiveLimit(quote["close"]), positiveLimit(quote["high"]), positiveLimit(quote["low"])
	if close == nil || high == nil || low == nil || day.UpLimit == nil || day.DownLimit == nil {
		return day
	}
	equal := func(a, b *float64) bool { return math.Abs(*a-*b) < 0.005 }
	switch {
	case equal(close, day.UpLimit):
		day.Status = "up"
		if equal(low, day.UpLimit) {
			day.Status = "one_price_up"
		}
	case equal(close, day.DownLimit):
		day.Status = "down"
		if equal(high, day.DownLimit) {
			day.Status = "one_price_down"
		}
	case equal(high, day.UpLimit) && equal(low, day.DownLimit):
		day.Status = "both_touched"
	case equal(high, day.UpLimit):
		day.Status = "opened_up"
	case equal(low, day.DownLimit):
		day.Status = "opened_down"
	default:
		day.Status = "normal"
	}
	return day
}

func positiveLimit(value any) *float64 {
	result := numberPtr(value)
	if result == nil || *result <= 0 || math.IsNaN(*result) || math.IsInf(*result, 0) {
		return nil
	}
	return result
}

// CurrentSessionLimits is independent of the latest available closing prices.
func (p *Tushare) CurrentSessionLimits(ctx context.Context, date string) (map[string]domain.MarketLimitDay, error) {
	if !p.Enabled() {
		return nil, errors.New("Tushare 未配置")
	}
	result := map[string]domain.MarketLimitDay{}
	for offset := 0; ; offset += 5000 {
		rows, err := p.query(ctx, "stk_limit", map[string]string{"trade_date": date, "limit": "5000", "offset": strconv.Itoa(offset)}, "ts_code,trade_date,pre_close,up_limit,down_limit")
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if stringValue(row["trade_date"]) == date {
				result[stringValue(row["ts_code"])] = marketLimitDay(date, nil, row)
			}
		}
		if len(rows) < 5000 {
			break
		}
	}
	return result, nil
}
