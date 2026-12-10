package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestQuoteFetchCannotFabricateMarketTimestamp(t *testing.T) {
	response := `{"rc":0,"data":{"diff":[{"f2":10,"f12":"600519"}]}}`
	client := &http.Client{Transport: barkTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response)), Header: make(http.Header)}, nil
	})}
	items, err := NewEastMoney(client).StockQuotes(context.Background(), []domain.InstrumentRequest{{Code: "600519", Type: "stock"}})
	if err != nil || !items["600519"].AsOf.IsZero() || items["600519"].FetchedAt.IsZero() {
		t.Fatal("missing exchange timestamp was replaced by fetch time")
	}
	response = `var hq_str_sh600519="Moutai,10,10,10,10,10,10,10,1,10,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,invalid,invalid,00";`
	items, err = NewSina(client).StockQuotes(context.Background(), []domain.InstrumentRequest{{Code: "600519", Type: "stock"}})
	if err != nil || !items["600519"].AsOf.IsZero() {
		t.Fatal("invalid Sina timestamp was replaced by fetch time")
	}
	response = `{"Data":{"LSJZList":[{"FSRQ":"invalid","DWJZ":"2.2431","JZZZL":"2.41"}]},"ErrCode":0}`
	if _, err = NewEastMoney(client).FundQuote(context.Background(), domain.InstrumentRequest{Code: "110003", Type: "fund"}); err == nil {
		t.Fatal("invalid NAV date accepted")
	}
}
