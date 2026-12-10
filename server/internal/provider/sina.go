package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

type Sina struct {
	client  *http.Client
	baseURL string
}

func NewSina(client *http.Client) *Sina {
	return &Sina{client: client, baseURL: "https://hq.sinajs.cn/list="}
}

func (p *Sina) StockQuotes(ctx context.Context, instruments []domain.InstrumentRequest) (map[string]domain.Quote, error) {
	requestByCode := make(map[string]domain.InstrumentRequest, len(instruments))
	symbols := make([]string, 0, len(instruments))
	for _, instrument := range instruments {
		code := normalizeCode(instrument.Code)
		if code == "" {
			continue
		}
		requestByCode[code] = instrument
		symbols = append(symbols, domain.MarketFor(code)+code)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+strings.Join(symbols, ","), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", "https://finance.sina.com.cn/")
	response, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("新浪行情请求失败 (%d)", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	result := make(map[string]domain.Quote, len(instruments))
	for _, line := range strings.Split(string(body), "\n") {
		marker := strings.Index(line, "hq_str_")
		equals := strings.IndexByte(line, '=')
		firstQuote := strings.IndexByte(line, '"')
		lastQuote := strings.LastIndexByte(line, '"')
		if marker < 0 || equals < 0 || firstQuote < 0 || lastQuote <= firstQuote {
			continue
		}
		symbol := line[marker+len("hq_str_") : equals]
		if len(symbol) < 3 {
			continue
		}
		code := symbol[2:]
		instrument, ok := requestByCode[code]
		if !ok {
			continue
		}
		fields := strings.Split(line[firstQuote+1:lastQuote], ",")
		if len(fields) < 32 {
			continue
		}
		open := parseSinaNumber(fields[1])
		previous := parseSinaNumber(fields[2])
		price := parseSinaNumber(fields[3])
		if price <= 0 {
			continue
		}
		change := price - previous
		changePercent := 0.0
		if previous > 0 {
			changePercent = change / previous * 100
		}
		var asOf time.Time
		if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", fields[30]+" "+fields[31], shanghaiLocation()); err == nil {
			asOf = parsed
		}
		assetType := strings.ToLower(strings.TrimSpace(instrument.Type))
		result[code] = domain.Quote{
			InstrumentID: domain.InstrumentID(code, assetType), Code: code,
			AssetType: assetType, Market: domain.MarketFor(code), Price: price,
			PriceKind: "trade", Change: change, ChangePercent: changePercent,
			Open: open, High: parseSinaNumber(fields[4]), Low: parseSinaNumber(fields[5]),
			LastClose: previous, Volume: parseSinaNumber(fields[8]), Amount: parseSinaNumber(fields[9]),
			Source: "sina_stock", AsOf: asOf, FetchedAt: now,
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("新浪批量行情未返回有效数据")
	}
	return result, nil
}

func parseSinaNumber(value string) float64 {
	number, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return number
}
