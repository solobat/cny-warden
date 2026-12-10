package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestTradingCalendarIncludesClosedWeekdaysAndPreviousSession(t *testing.T) {
	client := &http.Client{Transport: barkTransport(func(req *http.Request) (*http.Response, error) {
		var payload struct {
			APIName string            `json:"api_name"`
			Params  map[string]string `json:"params"`
		}
		_ = json.NewDecoder(req.Body).Decode(&payload)
		if payload.APIName != "trade_cal" || payload.Params["exchange"] != "SSE" || payload.Params["is_open"] != "" {
			t.Fatal("must include closed days, not weekday inference")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"fields":["cal_date","is_open","pretrade_date"],"items":[["20261001",0,"20260930"],["20261009",1,"20260930"]]}}`)), Header: make(http.Header)}, nil
	})}
	days, err := NewTushare(client, "test").TradingCalendar(context.Background(), "20261001", "20261009")
	if err != nil || len(days) != 2 || days[0].Open || !days[1].Open || days[1].PreviousDate != "20260930" {
		t.Fatalf("calendar=%+v err=%v", days, err)
	}
}
