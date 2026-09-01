package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDeepSeekAnalyzeUsesJSONModeWithoutLeakingKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if got := req.Header.Get("Authorization"); got != "Bearer local-secret" {
			t.Fatalf("unexpected authorization: %q", got)
		}
		var body deepSeekRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Model != "deepseek-test" || body.ResponseFormat["type"] != "json_object" {
			t.Fatalf("unexpected request: %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"deepseek-test","choices":[{"message":{"role":"assistant","content":"{\"summary\":\"ok\"}"}}],"usage":{"total_tokens":12}}`))
	}))
	defer server.Close()

	client := &http.Client{Timeout: time.Second}
	provider := NewDeepSeek(client, "local-secret", server.URL, "deepseek-test")
	content, model, usage, err := provider.Analyze(context.Background(), "system", []byte(`{"portfolio":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != `{"summary":"ok"}` || model != "deepseek-test" || usage.TotalTokens != 12 {
		t.Fatalf("unexpected result: content=%s model=%s usage=%#v", content, model, usage)
	}
}

func TestDeepSeekDisabledWithoutKey(t *testing.T) {
	provider := NewDeepSeek(&http.Client{}, "", "https://example.invalid", "deepseek-test")
	if provider.Enabled() {
		t.Fatal("provider should be disabled without a key")
	}
	if _, _, _, err := provider.Analyze(context.Background(), "system", nil); err == nil {
		t.Fatal("expected missing configuration error")
	}
}
