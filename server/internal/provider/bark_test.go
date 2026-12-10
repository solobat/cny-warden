package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type barkTransport func(*http.Request) (*http.Response, error)

func (f barkTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestP1BarkUsesConfiguredChannelAndRedactsFailures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.json")
	write := func(enabled bool, level string) {
		doc := map[string]any{"plans": []any{map[string]any{"planId": "attention-timely", "enabled": enabled, "targets": []any{map[string]any{"targetId": "bark-attention-timely", "provider": "bark", "enabled": true, "config": map[string]string{"deviceKey": "secret-device", "level": level, "sound": "alarm", "group": "risk-attention"}}}}}}
		b, _ := json.Marshal(doc)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(true, "timeSensitive")
	target, err := LoadP1BarkTarget(path)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: barkTransport(func(req *http.Request) (*http.Response, error) {
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if req.URL.String() != "https://api.day.app/push" || req.Method != "POST" || body["device_key"] != "secret-device" || body["level"] != "timeSensitive" || body["call"] != "" || body["title"] != "[P1] 测试" {
			t.Fatalf("incorrect Bark request: %s", req.Method)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":200}`)), Header: make(http.Header)}, nil
	})}
	if ambiguous, err := SendBark(context.Background(), client, target, "[P1] 测试", "正文"); err != nil || ambiguous {
		t.Fatalf("delivery: %v %v", ambiguous, err)
	}
	client.Transport = barkTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network error with secret-device")
	})
	ambiguous, err := SendBark(context.Background(), client, target, "test", "body")
	if !ambiguous || err == nil || strings.Contains(err.Error(), "secret-device") {
		t.Fatal("ambiguous errors must be redacted and never automatically retried")
	}
	write(false, "timeSensitive")
	if _, err := LoadP1BarkTarget(path); err == nil {
		t.Fatal("disabled plan accepted")
	}
	write(true, "critical")
	if _, err := LoadP1BarkTarget(path); err == nil {
		t.Fatal("P0 escalation accepted")
	}
}

func TestBarkOnlyExplicitRejectionCanRetry(t *testing.T) {
	for _, tt := range []struct {
		status    int
		body      string
		ambiguous bool
	}{
		{400, `{"code":400}`, false}, {500, `oops`, true}, {200, `{}`, true}, {200, `{"code":200}`, false},
	} {
		client := &http.Client{Transport: barkTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body)), Header: make(http.Header)}, nil
		})}
		ambiguous, err := SendBark(context.Background(), client, BarkTarget{DeviceKey: "test"}, "title", "body")
		if ambiguous != tt.ambiguous {
			t.Fatalf("status %d: %v", tt.status, err)
		}
		if (tt.body == `{"code":200}`) != (err == nil) {
			t.Fatalf("unexpected acknowledgement: %v", err)
		}
	}
}
