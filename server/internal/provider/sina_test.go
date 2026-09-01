package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestSinaStockQuotes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("var hq_str_sh600519=\"Moutai,1328.360,1328.360,1306.450,1333.800,1303.500,1306.450,1306.460,4268859,5600615349.000,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,2026-08-05,15:34:59,00\";\n"))
	}))
	defer server.Close()

	provider := NewSina(server.Client())
	provider.baseURL = server.URL + "?list="
	quotes, err := provider.StockQuotes(context.Background(), []domain.InstrumentRequest{{Code: "600519", Type: "stock"}})
	if err != nil {
		t.Fatal(err)
	}
	quote := quotes["600519"]
	if quote.Price != 1306.45 || quote.Source != "sina_stock" || quote.InstrumentID != "CN:STOCK:SH:600519" {
		t.Fatalf("unexpected quote: %#v", quote)
	}
}
