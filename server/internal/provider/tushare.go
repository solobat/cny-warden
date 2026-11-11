package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

type Tushare struct {
	client  *http.Client
	token   string
	baseURL string
}

func NewTushare(client *http.Client, token string) *Tushare {
	return &Tushare{client: client, token: strings.TrimSpace(token), baseURL: "https://api.tushare.pro"}
}

func (p *Tushare) Enabled() bool { return p.token != "" }

type tushareResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data *struct {
		Fields []string `json:"fields"`
		Items  [][]any  `json:"items"`
	} `json:"data"`
}

func (p *Tushare) Research(ctx context.Context, code string) (domain.ResearchBundle, error) {
	if !p.Enabled() {
		return domain.ResearchBundle{}, errors.New("本地后端未配置 TUSHARE_TOKEN")
	}
	tsCode := toTSCode(code)
	end := time.Now()
	start := end.AddDate(0, 0, -45)
	dateParams := map[string]string{
		"ts_code":    tsCode,
		"start_date": start.Format("20060102"),
		"end_date":   end.Format("20060102"),
	}
	type result struct {
		rows []map[string]any
		err  error
	}
	results := make([]result, 2)
	channels := make([]chan result, 2)
	for i := range channels {
		channels[i] = make(chan result, 1)
	}
	go func() {
		rows, err := p.query(ctx, "daily_basic", dateParams, "ts_code,trade_date,pe_ttm,pb,dv_ttm,turnover_rate,volume_ratio,total_mv")
		channels[0] <- result{rows: rows, err: err}
	}()
	go func() {
		rows, err := p.query(ctx, "fina_indicator", map[string]string{"ts_code": tsCode}, "ts_code,ann_date,end_date,eps,roe,roic,grossprofit_margin,netprofit_margin,or_yoy,netprofit_yoy,debt_to_assets,ocfps,ocf_to_or,fcff")
		channels[1] <- result{rows: rows, err: err}
	}()
	for i := range channels {
		results[i] = <-channels[i]
	}
	bundle := domain.ResearchBundle{FinancialHistory: []domain.FinancialMetrics{}, Warnings: []string{}, UpdatedAt: time.Now()}
	if results[0].err != nil {
		bundle.Warnings = append(bundle.Warnings, "每日指标："+results[0].err.Error())
	} else if len(results[0].rows) > 0 {
		sort.Slice(results[0].rows, func(i, j int) bool {
			return stringValue(results[0].rows[i]["trade_date"]) > stringValue(results[0].rows[j]["trade_date"])
		})
		row := results[0].rows[0]
		bundle.Valuation = &domain.ValuationMetrics{
			TradeDate: stringValue(row["trade_date"]), PETTM: numberPtr(row["pe_ttm"]), PB: numberPtr(row["pb"]),
			DividendYield: numberPtr(row["dv_ttm"]), TurnoverRate: numberPtr(row["turnover_rate"]),
			VolumeRatio: numberPtr(row["volume_ratio"]), TotalMarketValue: numberPtr(row["total_mv"]),
		}
	}
	if results[1].err != nil {
		bundle.Warnings = append(bundle.Warnings, "财务指标："+results[1].err.Error())
	} else if len(results[1].rows) > 0 {
		sort.Slice(results[1].rows, func(i, j int) bool {
			return stringValue(results[1].rows[i]["end_date"]) > stringValue(results[1].rows[j]["end_date"])
		})
		seenPeriods := make(map[string]struct{})
		for _, row := range results[1].rows {
			period := stringValue(row["end_date"])
			if period == "" {
				continue
			}
			if _, exists := seenPeriods[period]; exists {
				continue
			}
			seenPeriods[period] = struct{}{}
			bundle.FinancialHistory = append(bundle.FinancialHistory, financialMetrics(row))
			if len(bundle.FinancialHistory) == 12 {
				break
			}
		}
		if len(bundle.FinancialHistory) > 0 {
			latest := bundle.FinancialHistory[0]
			bundle.Financial = &latest
		}
	}
	return bundle, nil
}

func financialMetrics(row map[string]any) domain.FinancialMetrics {
	return domain.FinancialMetrics{
		ReportDate: stringValue(row["end_date"]), AnnouncementDate: stringValue(row["ann_date"]),
		EPS: numberPtr(row["eps"]), ROE: numberPtr(row["roe"]), ROIC: numberPtr(row["roic"]),
		GrossMargin: numberPtr(row["grossprofit_margin"]), NetMargin: numberPtr(row["netprofit_margin"]),
		RevenueGrowth: numberPtr(row["or_yoy"]), ProfitGrowth: numberPtr(row["netprofit_yoy"]),
		DebtRatio: numberPtr(row["debt_to_assets"]), OperatingCashFlowPerShare: numberPtr(row["ocfps"]),
		OperatingCashFlowToRevenue: numberPtr(row["ocf_to_or"]), FreeCashFlow: numberPtr(row["fcff"]),
	}
}

func (p *Tushare) StockClassifications(ctx context.Context) ([]domain.Classification, error) {
	if !p.Enabled() {
		return nil, errors.New("本地后端未配置 TUSHARE_TOKEN")
	}
	rows, err := p.query(ctx, "stock_basic", map[string]string{"list_status": "L"}, "ts_code,symbol,name,area,industry,market")
	if err != nil {
		return nil, err
	}
	now := time.Now()
	items := make([]domain.Classification, 0, len(rows))
	for _, row := range rows {
		code := normalizeCode(stringValue(row["symbol"]))
		if code == "" {
			code = normalizeCode(stringValue(row["ts_code"]))
		}
		if code == "" {
			continue
		}
		area := stringValue(row["area"])
		sector := ""
		if area != "" {
			sector = area + "板块"
		}
		items = append(items, domain.Classification{
			Code: code, Name: stringValue(row["name"]), Market: stringValue(row["market"]),
			Area: area, Sector: sector, Industry: stringValue(row["industry"]),
			Source: "tushare_stock_basic", UpdatedAt: now,
		})
	}
	return items, nil
}

func (p *Tushare) MarketUniverse(ctx context.Context) (domain.MarketUniverse, error) {
	if !p.Enabled() {
		return domain.MarketUniverse{}, errors.New("本地后端未配置 TUSHARE_TOKEN")
	}
	basics, err := p.query(ctx, "stock_basic", map[string]string{"list_status": "L"}, "ts_code,symbol,name,area,industry,market,exchange,list_date,act_name,act_ent_type")
	if err != nil {
		return domain.MarketUniverse{}, err
	}
	tradeDate, dailyBasic, err := p.latestMarketRows(ctx, "daily_basic", "ts_code,trade_date,close,turnover_rate,volume_ratio,pe_ttm,pb,ps_ttm,dv_ttm,total_mv,circ_mv")
	if err != nil {
		return domain.MarketUniverse{}, err
	}
	daily, dailyErr := p.query(ctx, "daily", map[string]string{"trade_date": tradeDate}, marketDailyFields)
	if dailyErr != nil {
		daily = []map[string]any{}
	}
	basicByCode := rowsByString(dailyBasic, "ts_code")
	dailyByCode := rowsByString(daily, "ts_code")
	now := time.Now()
	universe := domain.MarketUniverse{GeneratedAt: now, TradeDate: tradeDate, Source: "tushare", RawCount: len(basics), Items: []domain.MarketStock{}}
	for _, row := range basics {
		exchange := strings.ToUpper(stringValue(row["exchange"]))
		if exchange != "SSE" && exchange != "SZSE" {
			continue
		}
		name := strings.TrimSpace(stringValue(row["name"]))
		upperName := strings.ToUpper(name)
		if strings.Contains(upperName, "ST") || strings.HasPrefix(upperName, "PT") {
			universe.ExcludedST++
			continue
		}
		tsCode := strings.ToUpper(stringValue(row["ts_code"]))
		metrics, ok := basicByCode[tsCode]
		if !ok {
			continue
		}
		totalMV := numberPtr(metrics["total_mv"])
		if totalMV == nil || *totalMV < 1_000_000 {
			universe.ExcludedSmallCap++
			continue
		}
		stock := domain.MarketStock{
			Code: normalizeCode(stringValue(row["symbol"])), TSCode: tsCode, Name: name,
			Exchange: exchange, Market: stringValue(row["market"]), Area: stringValue(row["area"]),
			Industry: stringValue(row["industry"]), ListDate: stringValue(row["list_date"]),
			Controller: stringValue(row["act_name"]), ControllerType: stringValue(row["act_ent_type"]),
			TradeDate: tradeDate, Close: numberPtr(metrics["close"]), TurnoverRate: numberPtr(metrics["turnover_rate"]),
			VolumeRatio: numberPtr(metrics["volume_ratio"]), PETTM: numberPtr(metrics["pe_ttm"]),
			PB: numberPtr(metrics["pb"]), PSTTM: numberPtr(metrics["ps_ttm"]), DividendYield: numberPtr(metrics["dv_ttm"]),
			TotalMarketValue: scaledNumberPtr(metrics["total_mv"], 10_000), CirculatingMarketValue: scaledNumberPtr(metrics["circ_mv"], 10_000),
		}
		if quote, found := dailyByCode[tsCode]; found {
			stock.ChangePercent = numberPtr(quote["pct_chg"])
			stock.Amount = scaledNumberPtr(quote["amount"], 1_000)
		}
		universe.Items = append(universe.Items, stock)
	}
	p.populateMarketLimits(ctx, &universe, daily)
	p.populateMarketRegulation(ctx, &universe)
	sort.Slice(universe.Items, func(i, j int) bool { return universe.Items[i].Code < universe.Items[j].Code })
	return universe, nil
}

func (p *Tushare) latestMarketRows(ctx context.Context, apiName, fields string) (string, []map[string]any, error) {
	end := time.Now()
	start := end.AddDate(0, 0, -14)
	calendar, err := p.query(ctx, "trade_cal", map[string]string{
		"exchange": "SSE", "is_open": "1", "start_date": start.Format("20060102"), "end_date": end.Format("20060102"),
	}, "cal_date,is_open")
	if err != nil {
		return "", nil, err
	}
	sort.Slice(calendar, func(i, j int) bool {
		return stringValue(calendar[i]["cal_date"]) > stringValue(calendar[j]["cal_date"])
	})
	var lastErr error
	for index, day := range calendar {
		if index >= 5 {
			break
		}
		date := stringValue(day["cal_date"])
		rows, queryErr := p.query(ctx, apiName, map[string]string{"trade_date": date}, fields)
		if queryErr != nil {
			lastErr = queryErr
			continue
		}
		if len(rows) > 0 {
			return date, rows, nil
		}
	}
	if lastErr != nil {
		return "", nil, lastErr
	}
	return "", nil, fmt.Errorf("Tushare %s 最近交易日没有返回数据", apiName)
}

func (p *Tushare) FinancialHistory(ctx context.Context, code string, limit int) ([]domain.FinancialMetrics, error) {
	if !p.Enabled() {
		return nil, errors.New("本地后端未配置 TUSHARE_TOKEN")
	}
	rows, err := p.query(ctx, "fina_indicator", map[string]string{"ts_code": toTSCode(code)}, "ts_code,ann_date,end_date,eps,roe,roic,grossprofit_margin,netprofit_margin,or_yoy,netprofit_yoy,debt_to_assets,ocfps,ocf_to_or,fcff")
	if err != nil {
		return nil, err
	}
	sort.Slice(rows, func(i, j int) bool { return stringValue(rows[i]["end_date"]) > stringValue(rows[j]["end_date"]) })
	seen := map[string]struct{}{}
	result := make([]domain.FinancialMetrics, 0, limit)
	for _, row := range rows {
		period := stringValue(row["end_date"])
		if period == "" {
			continue
		}
		if _, exists := seen[period]; exists {
			continue
		}
		seen[period] = struct{}{}
		result = append(result, financialMetrics(row))
		if len(result) == limit {
			break
		}
	}
	return result, nil
}

func (p *Tushare) MarketMacroEvidence(ctx context.Context) ([]domain.MarketEvidence, []string) {
	if !p.Enabled() {
		return nil, []string{"Tushare 未配置，宏观指标不可用"}
	}
	end := time.Now()
	start := end.AddDate(0, 0, -90)
	type result struct {
		rows []map[string]any
		err  error
	}
	indexCh, shiborCh := make(chan result, 1), make(chan result, 1)
	go func() {
		rows, err := p.query(ctx, "index_daily", map[string]string{
			"ts_code": "000300.SH", "start_date": start.Format("20060102"), "end_date": end.Format("20060102"),
		}, "ts_code,trade_date,close,pct_chg")
		indexCh <- result{rows: rows, err: err}
	}()
	go func() {
		rows, err := p.query(ctx, "shibor", map[string]string{
			"start_date": start.Format("20060102"), "end_date": end.Format("20060102"),
		}, "date,on,1w,1m,3m,1y")
		shiborCh <- result{rows: rows, err: err}
	}()
	indexResult, shiborResult := <-indexCh, <-shiborCh
	evidence := []domain.MarketEvidence{}
	warnings := []string{}
	if indexResult.err != nil {
		warnings = append(warnings, "沪深300趋势不可用："+indexResult.err.Error())
	} else {
		sort.Slice(indexResult.rows, func(i, j int) bool {
			return stringValue(indexResult.rows[i]["trade_date"]) > stringValue(indexResult.rows[j]["trade_date"])
		})
		if len(indexResult.rows) >= 6 {
			latest := indexResult.rows[0]
			close := numberPtr(latest["close"])
			return5 := marketReturn(close, numberPtr(indexResult.rows[min(5, len(indexResult.rows)-1)]["close"]))
			return20 := marketReturn(close, numberPtr(indexResult.rows[min(20, len(indexResult.rows)-1)]["close"]))
			volatility := annualizedVolatility(indexResult.rows, 20)
			evidence = append(evidence, domain.MarketEvidence{
				ID: "macro:csi300:" + stringValue(latest["trade_date"]), Type: "macro", Date: stringValue(latest["trade_date"]),
				Title: "沪深300趋势与波动", Source: "Tushare index_daily",
				Summary: fmt.Sprintf("收盘 %.2f；近5日 %.2f%%；近20日 %.2f%%；20日年化波动 %.2f%%", pointerNumber(close), return5, return20, volatility),
			})
		}
	}
	if shiborResult.err != nil {
		warnings = append(warnings, "SHIBOR 不可用："+shiborResult.err.Error())
	} else {
		sort.Slice(shiborResult.rows, func(i, j int) bool {
			return stringValue(shiborResult.rows[i]["date"]) > stringValue(shiborResult.rows[j]["date"])
		})
		if len(shiborResult.rows) > 0 {
			latest := shiborResult.rows[0]
			base := shiborResult.rows[min(20, len(shiborResult.rows)-1)]
			evidence = append(evidence, domain.MarketEvidence{
				ID: "macro:shibor:" + stringValue(latest["date"]), Type: "macro", Date: stringValue(latest["date"]),
				Title: "人民币资金价格", Source: "Tushare shibor",
				Summary: fmt.Sprintf("隔夜 %.4f%%（窗口变化 %+.4f）；1周 %.4f%%；3月 %.4f%%（窗口变化 %+.4f）；1年 %.4f%%",
					pointerNumber(numberPtr(latest["on"])), pointerNumber(numberPtr(latest["on"]))-pointerNumber(numberPtr(base["on"])),
					pointerNumber(numberPtr(latest["1w"])), pointerNumber(numberPtr(latest["3m"])),
					pointerNumber(numberPtr(latest["3m"]))-pointerNumber(numberPtr(base["3m"])), pointerNumber(numberPtr(latest["1y"]))),
			})
		}
	}
	return evidence, warnings
}

func marketReturn(latest, previous *float64) float64 {
	if latest == nil || previous == nil || *previous == 0 {
		return 0
	}
	return (*latest / *previous - 1) * 100
}

func annualizedVolatility(rows []map[string]any, limit int) float64 {
	values := make([]float64, 0, limit)
	for _, row := range rows {
		if value := numberPtr(row["pct_chg"]); value != nil {
			values = append(values, *value)
		}
		if len(values) == limit {
			break
		}
	}
	if len(values) < 2 {
		return 0
	}
	mean := 0.0
	for _, value := range values {
		mean += value
	}
	mean /= float64(len(values))
	variance := 0.0
	for _, value := range values {
		variance += (value - mean) * (value - mean)
	}
	variance /= float64(len(values) - 1)
	return math.Sqrt(variance) * math.Sqrt(250)
}

func pointerNumber(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func rowsByString(rows []map[string]any, field string) map[string]map[string]any {
	result := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		if key := strings.ToUpper(stringValue(row[field])); key != "" {
			result[key] = row
		}
	}
	return result
}

func scaledNumberPtr(value any, scale float64) *float64 {
	number := numberPtr(value)
	if number == nil {
		return nil
	}
	result := *number * scale
	return &result
}

func (p *Tushare) ValuationAssessment(ctx context.Context, code string) (domain.ValuationAssessment, error) {
	if !p.Enabled() {
		return domain.ValuationAssessment{}, errors.New("本地后端未配置 TUSHARE_TOKEN")
	}
	end := time.Now()
	start := end.AddDate(-3, 0, 0)
	rows, err := p.query(ctx, "daily_basic", map[string]string{
		"ts_code": toTSCode(code), "start_date": start.Format("20060102"), "end_date": end.Format("20060102"),
	}, "ts_code,trade_date,pe_ttm,pb,dv_ttm")
	if err != nil {
		return domain.ValuationAssessment{}, err
	}
	if len(rows) == 0 {
		return domain.ValuationAssessment{}, errors.New("Tushare 未返回历史估值")
	}
	sort.Slice(rows, func(i, j int) bool {
		return stringValue(rows[i]["trade_date"]) > stringValue(rows[j]["trade_date"])
	})
	latest := rows[0]
	pe := numberPtr(latest["pe_ttm"])
	pb := numberPtr(latest["pb"])
	peValues := positiveValues(rows, "pe_ttm")
	pbValues := positiveValues(rows, "pb")
	pePercentile := percentile(pe, peValues)
	pbPercentile := percentile(pb, pbValues)
	score := averagePointers(pePercentile, pbPercentile)
	zone := "unknown"
	if score != nil {
		switch {
		case *score <= 30:
			zone = "low"
		case *score >= 70:
			zone = "high"
		default:
			zone = "fair"
		}
	}
	sampleSize := max(len(peValues), len(pbValues))
	warning := ""
	if sampleSize < 60 {
		warning = "历史样本少于 60 个交易日，分位参考性有限"
	}
	return domain.ValuationAssessment{
		Code: normalizeCode(code), TradeDate: stringValue(latest["trade_date"]),
		PETTM: pe, PB: pb, DividendYield: numberPtr(latest["dv_ttm"]),
		PEPercentile: pePercentile, PBPercentile: pbPercentile, Score: score,
		Zone: zone, SampleSize: sampleSize, Warning: warning, UpdatedAt: time.Now(),
	}, nil
}

func positiveValues(rows []map[string]any, field string) []float64 {
	values := make([]float64, 0, len(rows))
	for _, row := range rows {
		if value := numberPtr(row[field]); value != nil && *value > 0 {
			values = append(values, *value)
		}
	}
	return values
}

func percentile(current *float64, values []float64) *float64 {
	if current == nil || *current <= 0 || len(values) == 0 {
		return nil
	}
	count := 0
	for _, value := range values {
		if value <= *current {
			count++
		}
	}
	result := float64(count) / float64(len(values)) * 100
	return &result
}

func averagePointers(values ...*float64) *float64 {
	total := 0.0
	count := 0
	for _, value := range values {
		if value != nil {
			total += *value
			count++
		}
	}
	if count == 0 {
		return nil
	}
	result := total / float64(count)
	return &result
}

func (p *Tushare) query(ctx context.Context, apiName string, params map[string]string, fields string) ([]map[string]any, error) {
	body, err := json.Marshal(map[string]any{"api_name": apiName, "token": p.token, "params": params, "fields": fields})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Tushare 网络请求失败 (%d)", response.StatusCode)
	}
	var payload tushareResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Code != 0 {
		return nil, errors.New(payload.Msg)
	}
	if payload.Data == nil {
		return []map[string]any{}, nil
	}
	rows := make([]map[string]any, 0, len(payload.Data.Items))
	for _, item := range payload.Data.Items {
		row := make(map[string]any, len(payload.Data.Fields))
		for index, field := range payload.Data.Fields {
			if index < len(item) {
				row[field] = item[index]
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func toTSCode(code string) string {
	code = normalizeCode(code)
	if len(code) > 0 && (code[0] == '4' || code[0] == '8' || code[0] == '9') {
		return code + ".BJ"
	}
	if len(code) > 0 && (code[0] == '5' || code[0] == '6') {
		return code + ".SH"
	}
	return code + ".SZ"
}

func numberPtr(value any) *float64 {
	if value == nil {
		return nil
	}
	number, err := strconv.ParseFloat(fmt.Sprint(value), 64)
	if err != nil {
		return nil
	}
	return &number
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
