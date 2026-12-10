package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/app"
	"github.com/tomasyang/cny-warden/server/internal/config"
	"github.com/tomasyang/cny-warden/server/internal/storage"
)

func TestRouterLocalSecurity(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "api.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg := config.Config{
		APIKey:         "test-key",
		AllowedOrigins: []string{"chrome-extension://*", "http://127.0.0.1:5175"},
		RequestTimeout: time.Second,
		MaxConcurrency: 1,
	}
	service := app.New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), store)
	handler := NewRouter(cfg, service)

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.Header.Set("Origin", "https://evil.example")
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("unexpected disallowed-origin status: %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected missing-key status: %d", response.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	request.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Fatalf("unexpected allowed response: status=%d headers=%v", response.Code, response.Header())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/portfolio/snapshots", strings.NewReader(`{"capturedAt":"2026-08-05T10:30:00+08:00","totalValue":123456,"dayChange":789,"positionCount":3}`))
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("unexpected snapshot create status: %d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/portfolio/snapshots?limit=10", nil)
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"totalValue":123456`) {
		t.Fatalf("unexpected snapshot history: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/portfolio", nil)
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"initialized":false`) {
		t.Fatalf("unexpected empty portfolio: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPut, "/api/v1/portfolio", strings.NewReader(`{"investments":[{"id":"holding-1","code":"600000","name":"浦发银行","type":"stock","amount":100,"averageCost":12.5,"targetPercentage":20}]}`))
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"revision":1`) {
		t.Fatalf("unexpected portfolio save: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/portfolio", nil)
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"code":"600000"`) {
		t.Fatalf("unexpected portfolio load: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/portfolio/advice", nil)
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"version":"stock-cash-guard-v2"`) || !strings.Contains(response.Body.String(), `"actionLabel":"补齐组合行情"`) || !strings.Contains(response.Body.String(), `"availableCash":0`) {
		t.Fatalf("unexpected portfolio advice: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/v1/portfolio/ai-analysis/latest", nil)
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"available":false`) || !strings.Contains(response.Body.String(), `"configured":false`) {
		t.Fatalf("unexpected latest AI analysis: status=%d body=%s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/portfolio/ai-analysis", strings.NewReader(`{"force":true}`))
	request.Header.Set("X-CNY-Warden-Key", "test-key")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "DeepSeek") {
		t.Fatalf("unexpected unconfigured AI status: status=%d body=%s", response.Code, response.Body.String())
	}
}
