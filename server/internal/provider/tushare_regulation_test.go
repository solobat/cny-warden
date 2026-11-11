package provider

import (
	"context"
	"encoding/json"
	"github.com/tomasyang/cny-warden/server/internal/domain"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegulationEventDatesAndMeaning(t *testing.T) {
	row := map[string]any{"ts_code": "688836.SH", "start_date": "2026-11-09", "end_date": "2026-11-20", "type": "重点提示"}
	event, ok := regulationEvent("stk_alert", "453", row, "20261011", "20261110")
	if !ok || event.Date != "20261109" || event.EndDate != "20261120" || event.Kind != "stk_alert" {
		t.Fatalf("unexpected alert: %#v", event)
	}
	row["start_date"] = "2026-11-11"
	if _, ok := regulationEvent("stk_alert", "453", row, "20261011", "20261110"); ok {
		t.Fatal("future notice leaked")
	}
	row = map[string]any{"ts_code": "688836.SH", "trade_date": "20261110", "suspend_type": "R"}
	event, ok = regulationEvent("suspend_d", "214", row, "20261011", "20261110")
	if !ok || event.Reason != "复牌" {
		t.Fatalf("resumption misclassified: %#v", event)
	}
	row["trade_date"] = "20261109"
	if _, ok := regulationEvent("suspend_d", "214", row, "20261011", "20261110"); ok {
		t.Fatal("stale suspension accepted")
	}
	row = map[string]any{"ts_code": "688836.SH", "trade_date": "2026-11-10", "reason": "连续三个交易日偏离值", "period": "2026-11-06—2026-11-10"}
	event, ok = regulationEvent("stk_shock", "451", row, "20261011", "20261110")
	if !ok || event.Reason != "连续三个交易日偏离值" || event.Period == "" {
		t.Fatalf("lost evidence: %#v", event)
	}
}

func TestMarketRegulationKeepsPartialCoverageExplicit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIName string `json:"api_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.APIName == "stk_shock" {
			_, _ = w.Write([]byte(`{"code":-1,"msg":"permission denied"}`))
			return
		}
		if request.APIName == "stk_high_shock" {
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","trade_date","reason"],"items":[["688836.SH","20261110","严重异常波动"]]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{"fields":[],"items":[]}}`))
	}))
	defer server.Close()
	p := NewTushare(server.Client(), "token")
	p.baseURL = server.URL
	universe := domain.MarketUniverse{TradeDate: "20261110", Items: []domain.MarketStock{{TSCode: "688836.SH"}, {TSCode: "600001.SH"}}}
	p.populateMarketRegulation(context.Background(), &universe)
	got := universe.Items[0].Regulation
	if got == nil || len(got.Warnings) != 1 || len(got.Events) != 1 || got.Events[0].Kind != "stk_high_shock" {
		t.Fatalf("lost partial coverage %#v", got)
	}
	if len(universe.Items[1].Regulation.Events) != 0 || len(universe.Items[1].Regulation.Warnings) != 1 {
		t.Fatal("events leaked between stocks or missing coverage lost")
	}
}
