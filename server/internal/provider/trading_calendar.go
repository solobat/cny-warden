package provider

import (
	"context"
	"errors"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func (p *Tushare) TradingCalendar(ctx context.Context, start, end string) ([]domain.TradingDay, error) {
	if !p.Enabled() {
		return nil, errors.New("交易日历未配置 Tushare")
	}
	rows, err := p.query(ctx, "trade_cal", map[string]string{"exchange": "SSE", "start_date": start, "end_date": end}, "cal_date,is_open,pretrade_date")
	if err != nil {
		return nil, errors.New("交易日历请求失败")
	}
	days := make([]domain.TradingDay, 0, len(rows))
	for _, row := range rows {
		date, previous := stringValue(row["cal_date"]), stringValue(row["pretrade_date"])
		open := numberPtr(row["is_open"])
		if _, err := time.Parse("20060102", date); err != nil || open == nil || (*open != 0 && *open != 1) {
			return nil, errors.New("交易日历数据无效")
		}
		if *open == 1 {
			if _, err := time.Parse("20060102", previous); err != nil || previous >= date {
				return nil, errors.New("交易日历缺少有效前一交易日")
			}
		}
		days = append(days, domain.TradingDay{Date: date, Open: *open == 1, PreviousDate: previous})
	}
	if len(days) == 0 {
		return nil, errors.New("交易日历为空")
	}
	return days, nil
}
