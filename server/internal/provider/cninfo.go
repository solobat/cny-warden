package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	pdfreader "github.com/ledongthuc/pdf"
	"github.com/tomasyang/cny-warden/server/internal/domain"
)

type CNInfo struct {
	client        *http.Client
	stockBaseURL  string
	queryURL      string
	staticBaseURL string
	stockMu       sync.Mutex
	stockMaps     map[string]map[string]cninfoStock
}

type cninfoStock struct {
	Code  string `json:"code"`
	Name  string `json:"zwjc"`
	OrgID string `json:"orgId"`
}

type cninfoStockResponse struct {
	StockList []cninfoStock `json:"stockList"`
}

type cninfoQueryResponse struct {
	Announcements []struct {
		Code       string `json:"secCode"`
		Name       string `json:"secName"`
		Title      string `json:"announcementTitle"`
		Time       int64  `json:"announcementTime"`
		AdjunctURL string `json:"adjunctUrl"`
	} `json:"announcements"`
}

func NewCNInfo(client *http.Client) *CNInfo {
	return &CNInfo{
		client:        client,
		stockBaseURL:  "https://www.cninfo.com.cn/new/data",
		queryURL:      "https://www.cninfo.com.cn/new/hisAnnouncement/query",
		staticBaseURL: "https://static.cninfo.com.cn",
		stockMaps:     make(map[string]map[string]cninfoStock),
	}
}

func (p *CNInfo) Reports(ctx context.Context, code string, limit int) ([]domain.CompanyReport, error) {
	code = normalizeCode(code)
	column, plate := cninfoMarket(code)
	if column == "" {
		return nil, errors.New("巨潮报告当前仅支持沪深 A 股")
	}
	// CNINFO publishes one subject mapping file named szse_stock.json for both
	// Shanghai and Shenzhen issuers; the query column still follows the market.
	stock, err := p.stock(ctx, "szse", code)
	if err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 12
	}
	if limit > 30 {
		limit = 30
	}
	form := url.Values{
		"stock":     {code + "," + stock.OrgID},
		"tabName":   {"fulltext"},
		"pageNum":   {"1"},
		"pageSize":  {"30"},
		"column":    {column},
		"plate":     {plate},
		"category":  {"category_ndbg_szsh;category_bndbg_szsh;category_yjdbg_szsh;category_sjdbg_szsh"},
		"seDate":    {time.Now().AddDate(-5, 0, 0).Format("2006-01-02") + "~" + time.Now().Format("2006-01-02")},
		"searchkey": {""},
		"secid":     {""},
		"trade":     {""},
		"sortName":  {""},
		"sortType":  {""},
		"isHLtitle": {"true"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.queryURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("Referer", "https://www.cninfo.com.cn/")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	var payload cninfoQueryResponse
	if err := p.doJSON(req, &payload); err != nil {
		return nil, err
	}
	now := time.Now()
	items := make([]domain.CompanyReport, 0, min(limit, len(payload.Announcements)))
	for _, row := range payload.Announcements {
		path := strings.TrimSpace(row.AdjunctURL)
		if path == "" || strings.Contains(path, "..") || !strings.HasPrefix(path, "finalpage/") {
			continue
		}
		title := stripHTML(row.Title)
		if title == "" {
			continue
		}
		date := time.UnixMilli(row.Time).In(time.Local).Format("20060102")
		sum := sha256.Sum256([]byte(path))
		items = append(items, domain.CompanyReport{
			ID: fmt.Sprintf("cninfo:%x", sum[:8]), Code: code, Name: firstNonEmpty(row.Name, stock.Name),
			Title: title, ReportType: reportType(title), DisclosureDate: date,
			URL: p.staticBaseURL + "/" + path, Source: "巨潮资讯", IsSummary: strings.Contains(title, "摘要"), FetchedAt: now,
		})
		if len(items) == limit {
			break
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].DisclosureDate > items[j].DisclosureDate })
	return items, nil
}

func (p *CNInfo) ExtractReportText(ctx context.Context, report domain.CompanyReport) (string, error) {
	parsed, err := url.Parse(report.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "static.cninfo.com.cn" || !strings.HasPrefix(parsed.Path, "/finalpage/") {
		return "", errors.New("报告 PDF 地址不受信任")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, report.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	response, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载报告失败 (%d)", response.StatusCode)
	}
	pdf, err := io.ReadAll(io.LimitReader(response.Body, 40<<20))
	if err != nil {
		return "", err
	}
	if len(pdf) < 5 || !bytes.Equal(pdf[:4], []byte("%PDF")) {
		return "", errors.New("巨潮返回内容不是 PDF")
	}
	temporary, err := os.CreateTemp("", "cny-warden-report-*.pdf")
	if err != nil {
		return "", err
	}
	path := temporary.Name()
	defer os.Remove(path)
	if _, err := temporary.Write(pdf); err != nil {
		_ = temporary.Close()
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	file, reader, err := pdfreader.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开报告 PDF: %w", err)
	}
	defer file.Close()
	var output strings.Builder
	for pageNumber := 1; pageNumber <= reader.NumPage() && output.Len() < 8<<20; pageNumber++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}
		page := reader.Page(pageNumber)
		if page.V.IsNull() {
			continue
		}
		pageText, pageErr := page.GetPlainText(nil)
		if pageErr != nil || strings.TrimSpace(pageText) == "" {
			continue
		}
		fmt.Fprintf(&output, "[PAGE %d]\n%s\n\n", pageNumber, pageText)
	}
	text := strings.TrimSpace(output.String())
	if text == "" {
		return "", errors.New("报告没有可提取文本")
	}
	return text, nil
}

func (p *CNInfo) stock(ctx context.Context, column, code string) (cninfoStock, error) {
	p.stockMu.Lock()
	defer p.stockMu.Unlock()
	if items := p.stockMaps[column]; items != nil {
		if stock, ok := items[code]; ok {
			return stock, nil
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.stockBaseURL+"/"+column+"_stock.json", nil)
	if err != nil {
		return cninfoStock{}, err
	}
	req.Header.Set("Referer", "https://www.cninfo.com.cn/")
	req.Header.Set("User-Agent", userAgent)
	var payload cninfoStockResponse
	if err := p.doJSON(req, &payload); err != nil {
		return cninfoStock{}, err
	}
	items := make(map[string]cninfoStock, len(payload.StockList))
	for _, item := range payload.StockList {
		items[item.Code] = item
	}
	p.stockMaps[column] = items
	stock, ok := items[code]
	if !ok || stock.OrgID == "" {
		return cninfoStock{}, errors.New("巨潮未找到该股票的披露主体")
	}
	return stock, nil
}

func (p *CNInfo) doJSON(req *http.Request, target interface{}) error {
	response, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("巨潮资讯返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(target); err != nil {
		return fmt.Errorf("解析巨潮资讯响应: %w", err)
	}
	return nil
}

func cninfoMarket(code string) (string, string) {
	if strings.HasPrefix(code, "6") {
		return "sse", "sh"
	}
	if strings.HasPrefix(code, "0") || strings.HasPrefix(code, "3") {
		return "szse", "sz"
	}
	return "", ""
}

func reportType(title string) string {
	switch {
	case strings.Contains(title, "半年度报告"):
		return "semiannual"
	case strings.Contains(title, "年度报告"):
		return "annual"
	case strings.Contains(title, "一季度报告"):
		return "q1"
	case strings.Contains(title, "三季度报告"):
		return "q3"
	default:
		return "periodic"
	}
}

func stripHTML(value string) string {
	value = strings.ReplaceAll(value, "<em>", "")
	value = strings.ReplaceAll(value, "</em>", "")
	value = strings.ReplaceAll(value, "&amp;", "&")
	return strings.TrimSpace(value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
