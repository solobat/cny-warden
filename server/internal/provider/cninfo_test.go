package provider

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCNInfoReportsUsesOfficialSubjectMapping(t *testing.T) {
	disclosureTime := time.Date(2026, 3, 31, 8, 0, 0, 0, time.Local).UnixMilli()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/new/data/szse_stock.json":
			body = `{"stockList":[{"code":"000333","zwjc":"美的集团","orgId":"9900005965"}]}`
		case "/new/hisAnnouncement/query":
			requestBody, _ := io.ReadAll(r.Body)
			form, err := url.ParseQuery(string(requestBody))
			if err != nil || form.Get("stock") != "000333,9900005965" {
				t.Fatalf("unexpected query form: %#v, %v", form, err)
			}
			body = fmt.Sprintf(`{"announcements":[{"secCode":"000333","secName":"美的集团","announcementTitle":"<em>2025年年度报告</em>","announcementTime":%d,"adjunctUrl":"finalpage/2026-03-31/report.PDF"}]}`, disclosureTime)
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}

	provider := NewCNInfo(client)
	items, err := provider.Reports(t.Context(), "000333", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ReportType != "annual" || items[0].IsSummary || items[0].Name != "美的集团" {
		t.Fatalf("unexpected reports: %#v", items)
	}
	if !strings.HasPrefix(items[0].URL, "https://static.cninfo.com.cn/finalpage/") {
		t.Fatalf("unexpected official PDF url: %s", items[0].URL)
	}
}

func TestCNInfoReportsUsesSharedSubjectMappingForShanghai(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/new/data/szse_stock.json" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"stockList":[{"code":"600519","zwjc":"贵州茅台","orgId":"gssh0600519"}]}`)), Header: make(http.Header)}, nil
		}
		if r.URL.Path == "/new/hisAnnouncement/query" {
			requestBody, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(requestBody))
			if form.Get("column") != "sse" || form.Get("stock") != "600519,gssh0600519" {
				t.Fatalf("unexpected Shanghai query: %#v", form)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"announcements":[]}`)), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found")), Header: make(http.Header)}, nil
	})}
	provider := NewCNInfo(client)
	if _, err := provider.Reports(t.Context(), "600519", 10); err != nil {
		t.Fatal(err)
	}
}

func TestReportTypeChecksSemiannualBeforeAnnualSubstring(t *testing.T) {
	if got := reportType("2025年半年度报告"); got != "semiannual" {
		t.Fatalf("half-year report must not be classified as annual: %s", got)
	}
	if got := reportType("2025年年度报告"); got != "annual" {
		t.Fatalf("annual report classification changed: %s", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
