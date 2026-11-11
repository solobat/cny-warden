package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTushareMarketUniverseFiltersSmallCapSTAndBeijing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIName string `json:"api_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch request.APIName {
		case "stock_basic":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","symbol","name","area","industry","market","exchange","list_date","act_name","act_ent_type"],"items":[["600001.SH","600001","合格公司","上海","制造业","主板","SSE","20000101","张三","个人"],["000002.SZ","000002","ST样本","深圳","地产","主板","SZSE","20000101","李四","个人"],["300003.SZ","300003","小市值","深圳","软件","创业板","SZSE","20100101","王五","个人"],["830001.BJ","830001","北交样本","北京","制造业","北交所","BSE","20200101","赵六","个人"]]}}`))
		case "trade_cal":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["cal_date","is_open"],"items":[["20260806","1"]]}}`))
		case "daily_basic":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","trade_date","close","turnover_rate","volume_ratio","pe_ttm","pb","ps_ttm","dv_ttm","total_mv","circ_mv"],"items":[["600001.SH","20260806",10,1,1,12,1.5,2,3,1500000,1200000],["000002.SZ","20260806",8,1,1,10,1,1,0,2000000,1800000],["300003.SZ","20260806",5,1,1,20,3,4,0,900000,800000],["830001.BJ","20260806",7,1,1,15,2,2,1,1500000,1300000]]}}`))
		case "stk_shock", "stk_high_shock", "stk_alert", "suspend_d":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":[],"items":[]}}`))
		case "stk_limit":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","trade_date","pre_close","up_limit","down_limit"],"items":[["600001.SH","20260806",10,11,9]]}}`))
		case "daily":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","trade_date","pct_chg","amount"],"items":[["600001.SH","20260806",1.2,50000]]}}`))
		default:
			t.Fatalf("unexpected api: %s", request.APIName)
		}
	}))
	defer server.Close()
	provider := NewTushare(server.Client(), "token")
	provider.baseURL = server.URL
	universe, err := provider.MarketUniverse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(universe.Items) != 1 || universe.Items[0].Code != "600001" {
		t.Fatalf("unexpected universe: %#v", universe.Items)
	}
	if universe.ExcludedST != 1 || universe.ExcludedSmallCap != 1 {
		t.Fatalf("unexpected exclusions: %#v", universe)
	}
	if universe.Items[0].TotalMarketValue == nil || *universe.Items[0].TotalMarketValue != 15_000_000_000 {
		t.Fatalf("market value must convert from 万元 to 元: %#v", universe.Items[0].TotalMarketValue)
	}
}

func TestTushareMarketMacroEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIName string `json:"api_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch request.APIName {
		case "index_daily":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","trade_date","close","pct_chg"],"items":[["000300.SH","20260805",110,1],["000300.SH","20260804",109,1],["000300.SH","20260803",108,1],["000300.SH","20260802",107,1],["000300.SH","20260801",106,1],["000300.SH","20260731",100,1]]}}`))
		case "shibor":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["date","on","1w","1m","3m","1y"],"items":[["20260805",1.3,1.4,1.5,1.6,1.7],["20260731",1.2,1.3,1.4,1.5,1.6]]}}`))
		default:
			t.Fatalf("unexpected api: %s", request.APIName)
		}
	}))
	defer server.Close()
	provider := NewTushare(server.Client(), "token")
	provider.baseURL = server.URL
	evidence, warnings := provider.MarketMacroEvidence(context.Background())
	if len(warnings) != 0 || len(evidence) != 2 || evidence[0].Type != "macro" || evidence[1].Type != "macro" {
		t.Fatalf("unexpected macro evidence=%#v warnings=%#v", evidence, warnings)
	}
}
