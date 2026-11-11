package provider

import (
	"context"
	"encoding/json"
	"github.com/tomasyang/cny-warden/server/internal/domain"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMarketLimitDay(t *testing.T) {
	for _, tc := range []struct {
		name             string
		close, high, low float64
		want             string
	}{
		{"rounded limit", 10.99, 10.99, 10, "up"},
		{"one price up", 10.99, 10.99, 10.99, "one_price_up"},
		{"one price down", 8.99, 8.99, 8.99, "one_price_down"},
		{"down", 8.99, 10, 8.99, "down"},
		{"opened up", 10.5, 10.99, 10, "opened_up"},
		{"opened down", 9.5, 10, 8.99, "opened_down"},
		{"both", 10, 10.99, 8.99, "both_touched"},
		{"normal", 10, 10.98, 9, "normal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quote := map[string]any{"trade_date": "20261110", "close": tc.close, "high": tc.high, "low": tc.low}
			limit := map[string]any{"trade_date": "20261110", "pre_close": 9.99, "up_limit": 10.99, "down_limit": 8.99}
			got := marketLimitDay("20261110", quote, limit)
			if got.Status != tc.want || got.UpPercent == nil || got.DownPercent == nil {
				t.Fatalf("got %#v", got)
			}
			if marketLimitDay("20261109", quote, limit).Status != "unknown" {
				t.Fatal("must reject mismatched dates")
			}
			if marketLimitDay("20261110", quote, nil).Status != "unknown" {
				t.Fatal("missing limits are unknown")
			}
			if marketLimitDay("20261110", nil, limit).Status != "unknown" {
				t.Fatal("missing daily is unknown")
			}
		})
	}
}

func TestMarketLimitsUseThreeExchangeSessions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIName string            `json:"api_name"`
			Params  map[string]string `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var fields []string
		rows := [][]any{}
		switch request.APIName {
		case "trade_cal":
			fields = []string{"cal_date", "is_open"}
			rows = [][]any{{"20261106", "1"}, {"20261109", "1"}, {"20261110", "1"}, {"20261108", "0"}, {"20261105", "1"}}
		case "daily":
			fields = []string{"ts_code", "trade_date", "close", "high", "low"}
			if request.Params["trade_date"] == "20261106" {
				rows = [][]any{{"600001.SH", "20261106", 11, 11, 10}}
			}
		case "stk_limit":
			fields = []string{"ts_code", "trade_date", "pre_close", "up_limit", "down_limit"}
			rows = [][]any{{"600001.SH", request.Params["trade_date"], 10, 11, 9}}
		default:
			t.Errorf("unexpected API %s", request.APIName)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"fields": fields, "items": rows}})
	}))
	defer server.Close()
	p := NewTushare(server.Client(), "token")
	p.baseURL = server.URL
	universe := domain.MarketUniverse{TradeDate: "20261110", Items: []domain.MarketStock{{TSCode: "600001.SH"}}}
	p.populateMarketLimits(context.Background(), &universe, []map[string]any{{"ts_code": "600001.SH", "trade_date": "20261110", "close": 9.0, "high": 10.0, "low": 9.0}})
	days := universe.Items[0].LimitHistory
	if len(days) != 3 || days[0].TradeDate != "20261110" || days[1].TradeDate != "20261109" || days[2].TradeDate != "20261106" {
		t.Fatalf("wrong sessions: %#v", days)
	}
	if days[0].Status != "down" || days[1].Status != "unknown" || days[2].Status != "up" {
		t.Fatalf("wrong statuses: %#v", days)
	}
}

func TestCurrentSessionLimitsDoNotReuseYesterday(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Params map[string]string `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.Params["trade_date"] != "20261111" {
			t.Error("must request today")
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","trade_date","pre_close","up_limit","down_limit"],"items":[["688836.SH","20261111",761.01,913.21,608.81],["600001.SH","20261110",10,11,9]]}}`))
	}))
	defer server.Close()
	p := NewTushare(server.Client(), "token")
	p.baseURL = server.URL
	got, err := p.CurrentSessionLimits(context.Background(), "20261111")
	if err != nil || len(got) != 1 || got["688836.SH"].TradeDate != "20261111" || *got["688836.SH"].UpLimit != 913.21 {
		t.Fatalf("wrong limits: %#v %v", got, err)
	}
}
