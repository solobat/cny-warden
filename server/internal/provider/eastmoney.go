package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

type EastMoney struct {
	client            *http.Client
	stockBatchBaseURL string
	fundNavBaseURL    string
	searchBaseURL     string
	announcementURL   string
	fastNewsURL       string
}

func NewEastMoney(client *http.Client) *EastMoney {
	return &EastMoney{
		client:            client,
		stockBatchBaseURL: "https://push2.eastmoney.com/api/qt/ulist.np/get",
		fundNavBaseURL:    "https://api.fund.eastmoney.com/f10/lsjz",
		searchBaseURL:     "https://searchapi.eastmoney.com/api/suggest/get",
		announcementURL:   "https://np-anotice-stock.eastmoney.com/api/security/ann",
		fastNewsURL:       "https://np-weblist.eastmoney.com/comm/web/getFastNewsList",
	}
}

type stockBatchResponse struct {
	RC   int `json:"rc"`
	Data *struct {
		Diff []struct {
			Price         float64 `json:"f2"`
			ChangePercent float64 `json:"f3"`
			Change        float64 `json:"f4"`
			Volume        float64 `json:"f5"`
			Amount        float64 `json:"f6"`
			Code          string  `json:"f12"`
			Name          string  `json:"f14"`
			High          float64 `json:"f15"`
			Low           float64 `json:"f16"`
			Open          float64 `json:"f17"`
			PreviousClose float64 `json:"f18"`
			Timestamp     int64   `json:"f124"`
		} `json:"diff"`
	} `json:"data"`
}

func (p *EastMoney) StockQuotes(ctx context.Context, instruments []domain.InstrumentRequest) (map[string]domain.Quote, error) {
	if len(instruments) == 0 {
		return map[string]domain.Quote{}, nil
	}
	requestByCode := make(map[string]domain.InstrumentRequest, len(instruments))
	secIDs := make([]string, 0, len(instruments))
	for _, instrument := range instruments {
		code := normalizeCode(instrument.Code)
		if code == "" {
			continue
		}
		requestByCode[code] = instrument
		secIDs = append(secIDs, secID(code))
	}
	params := url.Values{
		"fltt":   {"2"},
		"secids": {strings.Join(secIDs, ",")},
		"fields": {"f2,f3,f4,f5,f6,f12,f14,f15,f16,f17,f18,f124"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.stockBatchBaseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", "https://quote.eastmoney.com")
	req.Header.Set("User-Agent", userAgent)
	var payload stockBatchResponse
	if err := p.doJSON(req, &payload); err != nil {
		return nil, err
	}
	if payload.RC != 0 || payload.Data == nil {
		return nil, errors.New("东方财富批量行情未返回有效数据")
	}
	now := time.Now()
	result := make(map[string]domain.Quote, len(payload.Data.Diff))
	for _, row := range payload.Data.Diff {
		instrument, ok := requestByCode[row.Code]
		if !ok || row.Price <= 0 {
			continue
		}
		assetType := strings.ToLower(strings.TrimSpace(instrument.Type))
		if assetType == "" {
			assetType = inferType(row.Code, "")
		}
		// A fetch timestamp cannot prove the quote itself is current.
		var asOf time.Time
		if row.Timestamp > 0 {
			asOf = time.Unix(row.Timestamp, 0)
		}
		result[row.Code] = domain.Quote{
			InstrumentID:  domain.InstrumentID(row.Code, assetType),
			Code:          row.Code,
			Name:          row.Name,
			AssetType:     assetType,
			Market:        domain.MarketFor(row.Code),
			Price:         row.Price,
			PriceKind:     "trade",
			Change:        row.Change,
			ChangePercent: row.ChangePercent,
			Open:          row.Open,
			High:          row.High,
			Low:           row.Low,
			LastClose:     row.PreviousClose,
			Volume:        row.Volume * 100,
			Amount:        row.Amount,
			Source:        "eastmoney_stock",
			AsOf:          asOf,
			FetchedAt:     now,
		}
	}
	return result, nil
}

type fundNavResponse struct {
	Data *struct {
		List []struct {
			Date              string `json:"FSRQ"`
			UnitNAV           string `json:"DWJZ"`
			AccumulatedNAV    string `json:"LJJZ"`
			DailyGrowth       string `json:"JZZZL"`
			SubscriptionState string `json:"SGZT"`
			RedemptionState   string `json:"SHZT"`
		} `json:"LSJZList"`
	} `json:"Data"`
	ErrorCode int    `json:"ErrCode"`
	ErrorMsg  string `json:"ErrMsg"`
}

func (p *EastMoney) FundQuote(ctx context.Context, instrument domain.InstrumentRequest) (domain.Quote, error) {
	code := normalizeCode(instrument.Code)
	params := url.Values{
		"fundCode":  {code},
		"pageIndex": {"1"},
		"pageSize":  {"2"},
		"startDate": {""},
		"endDate":   {""},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.fundNavBaseURL+"?"+params.Encode(), nil)
	if err != nil {
		return domain.Quote{}, err
	}
	req.Header.Set("Referer", "https://fundf10.eastmoney.com/")
	req.Header.Set("User-Agent", userAgent)
	var payload fundNavResponse
	if err := p.doJSON(req, &payload); err != nil {
		return domain.Quote{}, err
	}
	if payload.ErrorCode != 0 {
		return domain.Quote{}, fmt.Errorf("天天基金返回错误: %s", payload.ErrorMsg)
	}
	if payload.Data == nil || len(payload.Data.List) == 0 {
		return domain.Quote{}, errors.New("天天基金未返回单位净值")
	}
	latest := payload.Data.List[0]
	price, err := strconv.ParseFloat(latest.UnitNAV, 64)
	if err != nil || price <= 0 {
		return domain.Quote{}, errors.New("天天基金单位净值格式无效")
	}
	changePercent, _ := strconv.ParseFloat(latest.DailyGrowth, 64)
	previous := 0.0
	if len(payload.Data.List) > 1 {
		previous, _ = strconv.ParseFloat(payload.Data.List[1].UnitNAV, 64)
	}
	asOf, err := time.ParseInLocation("2006-01-02", latest.Date, shanghaiLocation())
	if err != nil {
		return domain.Quote{}, errors.New("基金净值日期无效")
	}
	return domain.Quote{
		InstrumentID:  domain.InstrumentID(code, "fund"),
		Code:          code,
		AssetType:     "fund",
		Price:         price,
		PriceKind:     "nav",
		Change:        price - previous,
		ChangePercent: changePercent,
		LastClose:     previous,
		Source:        "eastmoney_fund",
		AsOf:          asOf,
		FetchedAt:     time.Now(),
	}, nil
}

type searchResponse struct {
	Table *struct {
		Data []struct {
			Code             string `json:"Code"`
			Name             string `json:"Name"`
			SecurityTypeName string `json:"SecurityTypeName"`
			Industry         string `json:"Industry"`
		} `json:"Data"`
	} `json:"QuotationCodeTable"`
}

func (p *EastMoney) Search(ctx context.Context, query string) ([]domain.SearchResult, error) {
	params := url.Values{"cb": {"jQuery"}, "input": {query}, "token": {"D43BF40C"}, "type": {"14"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.searchBaseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", "https://quote.eastmoney.com")
	req.Header.Set("User-Agent", userAgent)
	response, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("东方财富搜索请求失败 (%d)", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(body))
	open := strings.IndexByte(text, '(')
	close := strings.LastIndexByte(text, ')')
	if open < 0 || close <= open {
		return nil, errors.New("东方财富搜索返回了无效 JSONP")
	}
	text = text[open+1 : close]
	var payload searchResponse
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return nil, fmt.Errorf("解析东方财富搜索结果: %w", err)
	}
	if payload.Table == nil {
		return []domain.SearchResult{}, nil
	}
	items := make([]domain.SearchResult, 0, min(12, len(payload.Table.Data)))
	for _, row := range payload.Table.Data {
		if row.Code == "" || row.Name == "" {
			continue
		}
		items = append(items, domain.SearchResult{
			Code:     row.Code,
			Name:     row.Name,
			Type:     inferType(row.Code, row.SecurityTypeName),
			Market:   domain.MarketFor(row.Code),
			Sector:   row.SecurityTypeName,
			Industry: row.Industry,
		})
		if len(items) == 12 {
			break
		}
	}
	return items, nil
}

type announcementResponse struct {
	Success int    `json:"success"`
	Message string `json:"message"`
	Data    *struct {
		List []struct {
			ArticleCode string `json:"art_code"`
			Codes       []struct {
				StockCode string `json:"stock_code"`
			} `json:"codes"`
			Title      string `json:"title"`
			TitleCN    string `json:"title_ch"`
			NoticeDate string `json:"notice_date"`
			Columns    []struct {
				Name string `json:"column_name"`
			} `json:"columns"`
		} `json:"list"`
	} `json:"data"`
}

func (p *EastMoney) AnnouncementsForStocks(ctx context.Context, codes []string, limit int) (map[string][]domain.MarketEvidence, error) {
	requested := make(map[string]struct{}, len(codes))
	cleaned := make([]string, 0, len(codes))
	for _, code := range codes {
		code = normalizeCode(code)
		if code == "" {
			continue
		}
		if _, exists := requested[code]; exists {
			continue
		}
		requested[code] = struct{}{}
		cleaned = append(cleaned, code)
	}
	result := make(map[string][]domain.MarketEvidence, len(cleaned))
	if len(cleaned) == 0 {
		return result, nil
	}
	if limit < len(cleaned) {
		limit = len(cleaned)
	}
	if limit > 100 {
		limit = 100
	}
	params := url.Values{
		"sr": {"-1"}, "page_size": {strconv.Itoa(limit)}, "page_index": {"1"},
		"ann_type": {"A"}, "client_source": {"web"}, "stock_list": {strings.Join(cleaned, ",")},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.announcementURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	var payload announcementResponse
	if err := p.doJSON(req, &payload); err != nil {
		return nil, err
	}
	if payload.Success != 1 {
		return nil, fmt.Errorf("东方财富公告暂不可用: %s", payload.Message)
	}
	if payload.Data == nil {
		return result, nil
	}
	cutoff := time.Now().AddDate(0, 0, -45).Format("20060102")
	for _, row := range payload.Data.List {
		date := strings.ReplaceAll(firstN(row.NoticeDate, 10), "-", "")
		if row.ArticleCode == "" || date == "" || date < cutoff {
			continue
		}
		title := firstNonEmpty(row.TitleCN, row.Title)
		category := ""
		if len(row.Columns) > 0 {
			category = row.Columns[0].Name
		}
		for _, security := range row.Codes {
			code := normalizeCode(security.StockCode)
			if _, ok := requested[code]; !ok || len(result[code]) >= 4 {
				continue
			}
			result[code] = append(result[code], domain.MarketEvidence{
				ID: "notice:" + row.ArticleCode, Type: "announcement", Code: code, Date: date,
				Title: title, Summary: category,
				URL: fmt.Sprintf("https://data.eastmoney.com/notices/detail/%s/%s.html", code, row.ArticleCode), Source: "东方财富公告",
			})
		}
	}
	return result, nil
}

type fastNewsResponse struct {
	Code json.RawMessage `json:"code"`
	Data *struct {
		Items []struct {
			Code      string   `json:"code"`
			ShowTime  string   `json:"showTime"`
			Title     string   `json:"title"`
			Summary   string   `json:"summary"`
			StockList []string `json:"stockList"`
		} `json:"fastNewsList"`
	} `json:"data"`
}

func (p *EastMoney) MarketNews(ctx context.Context, limit int) ([]domain.MarketEvidence, error) {
	if limit < 1 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	params := url.Values{
		"client": {"web"}, "biz": {"web_724"}, "fastColumn": {"102"},
		"pageSize": {strconv.Itoa(limit)}, "sortEnd": {"0"}, "req_trace": {strconv.FormatInt(time.Now().UnixNano(), 10)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.fastNewsURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	var payload fastNewsResponse
	if err := p.doJSON(req, &payload); err != nil {
		return nil, err
	}
	if strings.Trim(string(payload.Code), "\"") != "1" || payload.Data == nil {
		return nil, errors.New("东方财富市场快讯暂不可用")
	}
	items := make([]domain.MarketEvidence, 0, len(payload.Data.Items))
	for _, row := range payload.Data.Items {
		if strings.TrimSpace(row.Code) == "" || strings.TrimSpace(row.Title) == "" {
			continue
		}
		items = append(items, domain.MarketEvidence{
			ID: "news:" + row.Code, Type: "news", Date: strings.ReplaceAll(firstN(row.ShowTime, 10), "-", ""),
			Title: strings.TrimSpace(row.Title), Summary: strings.TrimSpace(row.Summary),
			URL: "https://finance.eastmoney.com/a/" + row.Code + ".html", Source: "东方财富市场快讯",
		})
	}
	return items, nil
}

func (p *EastMoney) Announcements(ctx context.Context, code string, limit int) ([]domain.Announcement, error) {
	code = normalizeCode(code)
	if limit < 1 {
		limit = 12
	}
	if limit > 50 {
		limit = 50
	}
	params := url.Values{
		"sr":            {"-1"},
		"page_size":     {strconv.Itoa(limit)},
		"page_index":    {"1"},
		"ann_type":      {"A"},
		"client_source": {"web"},
		"stock_list":    {code},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.announcementURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	var payload announcementResponse
	if err := p.doJSON(req, &payload); err != nil {
		return nil, err
	}
	if payload.Success != 1 {
		return nil, fmt.Errorf("东方财富公告暂不可用: %s", payload.Message)
	}
	if payload.Data == nil {
		return []domain.Announcement{}, nil
	}
	items := make([]domain.Announcement, 0, len(payload.Data.List))
	for _, row := range payload.Data.List {
		if row.ArticleCode == "" || row.NoticeDate == "" {
			continue
		}
		title := row.TitleCN
		if title == "" {
			title = row.Title
		}
		category := ""
		if len(row.Columns) > 0 {
			category = row.Columns[0].Name
		}
		items = append(items, domain.Announcement{
			Date:     strings.ReplaceAll(firstN(row.NoticeDate, 10), "-", ""),
			Title:    title,
			URL:      fmt.Sprintf("https://data.eastmoney.com/notices/detail/%s/%s.html", code, row.ArticleCode),
			Category: category,
			Source:   "东方财富",
		})
	}
	return items, nil
}

func (p *EastMoney) doJSON(req *http.Request, target any) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		response, err := p.client.Do(req.Clone(req.Context()))
		if err != nil {
			lastErr = err
		} else {
			body, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20))
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK {
				lastErr = fmt.Errorf("上游请求失败 (%d)", response.StatusCode)
			} else if readErr != nil {
				lastErr = readErr
			} else if err := json.Unmarshal(body, target); err != nil {
				lastErr = fmt.Errorf("解析上游响应: %w", err)
			} else {
				return nil
			}
		}
		if attempt == 0 {
			select {
			case <-time.After(120 * time.Millisecond):
			case <-req.Context().Done():
				return req.Context().Err()
			}
		}
	}
	return lastErr
}

func normalizeCode(code string) string {
	value := strings.ToUpper(strings.TrimSpace(code))
	for _, prefix := range []string{"SH", "SZ", "BJ"} {
		value = strings.TrimPrefix(value, prefix)
	}
	for _, suffix := range []string{".SH", ".SZ", ".BJ"} {
		value = strings.TrimSuffix(value, suffix)
	}
	return value
}

func secID(code string) string {
	if strings.HasPrefix(code, "HK") {
		return "116." + strings.TrimPrefix(code, "HK")
	}
	if market := domain.MarketFor(code); market == "sh" {
		return "1." + code
	}
	return "0." + code
}

func inferType(code, hint string) string {
	upperHint := strings.ToUpper(hint)
	if strings.Contains(upperHint, "ETF") {
		return "etf"
	}
	if strings.Contains(upperHint, "LOF") || strings.Contains(hint, "基金") {
		return "fund"
	}
	if strings.Contains(hint, "股票") || strings.Contains(hint, "A股") || strings.Contains(hint, "深A") || strings.Contains(hint, "沪A") {
		return "stock"
	}
	code = normalizeCode(code)
	if strings.HasPrefix(code, "51") || strings.HasPrefix(code, "56") || strings.HasPrefix(code, "588") || strings.HasPrefix(code, "159") {
		return "etf"
	}
	if strings.HasPrefix(code, "11") || strings.HasPrefix(code, "12") {
		return "bond"
	}
	if strings.HasPrefix(code, "15") || strings.HasPrefix(code, "16") || strings.HasPrefix(code, "50") {
		return "fund"
	}
	return "stock"
}

func shanghaiLocation() *time.Location {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*60*60)
	}
	return location
}

func firstN(value string, length int) string {
	if len(value) <= length {
		return value
	}
	return value[:length]
}

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36"
