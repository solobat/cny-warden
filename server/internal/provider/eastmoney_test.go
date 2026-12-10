package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestEastMoneyStockQuotes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("secids"); got != "1.600519,1.510300" {
			t.Fatalf("unexpected secids: %s", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"rc":0,"data":{"diff":[{"f2":1420.5,"f3":1.2,"f4":16.8,"f5":10,"f6":200,"f12":"600519","f14":"贵州茅台","f15":1430,"f16":1400,"f17":1405,"f18":1403.7,"f124":1700000000},{"f2":4.1,"f3":0.5,"f4":0.02,"f5":20,"f6":300,"f12":"510300","f14":"沪深300ETF","f15":4.2,"f16":4.0,"f17":4.05,"f18":4.08,"f124":1700000000}]}}`))
	}))
	defer server.Close()

	provider := NewEastMoney(server.Client())
	provider.stockBatchBaseURL = server.URL
	quotes, err := provider.StockQuotes(context.Background(), []domain.InstrumentRequest{
		{Code: "600519", Type: "stock"},
		{Code: "510300", Type: "etf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if quotes["600519"].InstrumentID != "CN:STOCK:SH:600519" || quotes["510300"].AssetType != "etf" {
		t.Fatalf("unexpected quotes: %#v", quotes)
	}
}

func TestEastMoneyFundQuote(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("fundCode"); got != "110003" {
			t.Fatalf("unexpected fund code: %s", got)
		}
		if r.Header.Get("Referer") != "https://fundf10.eastmoney.com/" {
			t.Fatal("missing fund referer")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Data":{"LSJZList":[{"FSRQ":"2026-08-04","DWJZ":"2.2431","LJJZ":"3.1000","JZZZL":"2.41"},{"FSRQ":"2026-08-03","DWJZ":"2.1903","LJJZ":"3.0500","JZZZL":"0.10"}]},"ErrCode":0,"ErrMsg":null}`))
	}))
	defer server.Close()

	provider := NewEastMoney(server.Client())
	provider.fundNavBaseURL = server.URL
	quote, err := provider.FundQuote(context.Background(), domain.InstrumentRequest{Code: "110003", Type: "fund"})
	if err != nil {
		t.Fatal(err)
	}
	if quote.Price != 2.2431 || quote.PriceKind != "nav" || quote.InstrumentID != "CN:FUND:110003" {
		t.Fatalf("unexpected quote: %#v", quote)
	}
	if quote.AsOf.Format(time.DateOnly) != "2026-08-04" {
		t.Fatalf("unexpected NAV date: %s", quote.AsOf)
	}
}

func TestEastMoneyBatchAnnouncementsPreserveSecurityEvidence(t *testing.T) {
	noticeDate := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("stock_list"); got != "000333,600519" {
			t.Fatalf("unexpected stock list: %s", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"success":1,"data":{"list":[{"art_code":"AN1","codes":[{"stock_code":"000333"}],"notice_date":"%s 00:00:00","title":"回购进展公告","columns":[{"column_name":"回购"}]}]}}`, noticeDate)
	}))
	defer server.Close()
	provider := NewEastMoney(server.Client())
	provider.announcementURL = server.URL
	items, err := provider.AnnouncementsForStocks(context.Background(), []string{"000333", "600519"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items["000333"]) != 1 || items["000333"][0].ID != "notice:AN1" || items["000333"][0].Code != "000333" {
		t.Fatalf("unexpected announcement evidence: %#v", items)
	}
}

func TestEastMoneyMarketNewsCreatesTraceableEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":1,"data":{"fastNewsList":[{"code":"NEWS1","showTime":"2026-08-06 02:30:00","title":"人民币利率变化","summary":"市场资金价格更新","stockList":[]}]}}`))
	}))
	defer server.Close()
	provider := NewEastMoney(server.Client())
	provider.fastNewsURL = server.URL
	items, err := provider.MarketNews(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "news:NEWS1" || items[0].Date != "20260806" {
		t.Fatalf("unexpected market news evidence: %#v", items)
	}
}
