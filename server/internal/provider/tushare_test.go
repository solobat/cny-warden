package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTushareStockClassifications(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":null,"data":{"fields":["ts_code","symbol","name","area","industry","market"],"items":[["600519.SH","600519","贵州茅台","贵州","白酒","主板"],["002594.SZ","002594","比亚迪","深圳","汽车整车","主板"]]}}`))
	}))
	defer server.Close()

	provider := NewTushare(server.Client(), "test-token")
	provider.baseURL = server.URL
	items, err := provider.StockClassifications(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Industry != "白酒" || items[0].Sector != "贵州板块" || items[1].Code != "002594" {
		t.Fatalf("unexpected classifications: %#v", items)
	}
}

func TestTushareCompanyQualityEvidenceAggregatesAvailableSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIName string `json:"api_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch request.APIName {
		case "fina_mainbz":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","end_date","bz_item","bz_code","bz_sales","bz_profit","bz_cost","curr_type"],"items":[["600519.SH","20251231","茅台酒","P",1000,900,100,"CNY"],["600519.SH","20241231","茅台酒","P",900,800,100,"CNY"]]}}`))
		case "dividend":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","end_date","ann_date","div_proc","cash_div_tax","imp_ann_date"],"items":[["600519.SH","20251231","20260401","实施",30,"20260601"]]}}`))
		case "pledge_stat":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","end_date","pledge_count","pledge_ratio"],"items":[["600519.SH","20260801",0,0]]}}`))
		case "stk_holdertrade":
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","ann_date","holder_name","holder_type","in_de","change_ratio"],"items":[["600519.SH","20260701","控股股东","C","IN",0.1]]}}`))
		default:
			t.Fatalf("unexpected api: %s", request.APIName)
		}
	}))
	defer server.Close()

	provider := NewTushare(server.Client(), "test-token")
	provider.baseURL = server.URL
	items, warnings := provider.CompanyQualityEvidence(context.Background(), "600519")
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %#v", warnings)
	}
	if len(items) != 5 {
		t.Fatalf("expected two business periods plus three governance sources, got %#v", items)
	}
	if items[0].Type != "business_composition" || items[2].Type != "dividend" || items[3].Type != "pledge" || items[4].Type != "holder_trade" {
		t.Fatalf("unexpected source ordering/types: %#v", items)
	}
}

func TestTushareCompanyQualityEvidenceIsolatesPermissionFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			APIName string `json:"api_name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		w.Header().Set("Content-Type", "application/json")
		if request.APIName == "dividend" {
			_, _ = w.Write([]byte(`{"code":0,"data":{"fields":["ts_code","end_date","ann_date","div_proc","cash_div_tax"],"items":[["600519.SH","20251231","20260401","实施",30]]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":-1,"msg":"抱歉，您没有接口访问权限"}`))
	}))
	defer server.Close()

	provider := NewTushare(server.Client(), "test-token")
	provider.baseURL = server.URL
	items, warnings := provider.CompanyQualityEvidence(context.Background(), "600519")
	if len(items) != 1 || items[0].Type != "dividend" {
		t.Fatalf("available source should survive partial failures: %#v", items)
	}
	if len(warnings) != 3 {
		t.Fatalf("expected three isolated permission warnings, got %#v", warnings)
	}
}

func TestTushareValuationAssessment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":null,"data":{"fields":["ts_code","trade_date","pe_ttm","pb","dv_ttm"],"items":[["600519.SH","20260805",20,6,4],["600519.SH","20260804",30,8,3],["600519.SH","20260803",10,4,5]]}}`))
	}))
	defer server.Close()

	provider := NewTushare(server.Client(), "test-token")
	provider.baseURL = server.URL
	item, err := provider.ValuationAssessment(context.Background(), "600519")
	if err != nil {
		t.Fatal(err)
	}
	if item.TradeDate != "20260805" || item.PEPercentile == nil || item.PBPercentile == nil || item.Zone != "fair" {
		t.Fatalf("unexpected valuation: %#v", item)
	}
}
