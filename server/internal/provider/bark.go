package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// BarkTarget never appears in API responses or logs: its address is a credential.
type BarkTarget struct {
	DeviceKey  string `json:"deviceKey"`
	WebhookURL string `json:"webhookUrl"`
	Level      string `json:"level"`
	Sound      string `json:"sound"`
	Group      string `json:"group"`
}

func LoadP1BarkTarget(path string) (BarkTarget, error) {
	var document struct {
		Plans []struct {
			ID      string `json:"planId"`
			Enabled bool   `json:"enabled"`
			Targets []struct {
				ID       string     `json:"targetId"`
				Provider string     `json:"provider"`
				Enabled  bool       `json:"enabled"`
				Config   BarkTarget `json:"config"`
			} `json:"targets"`
		} `json:"plans"`
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return BarkTarget{}, errors.New("无法读取 Bark 预案配置")
	}
	if json.Unmarshal(data, &document) != nil {
		return BarkTarget{}, errors.New("Bark 预案格式无效")
	}
	for _, plan := range document.Plans {
		if plan.ID != "attention-timely" || !plan.Enabled {
			continue
		}
		for _, target := range plan.Targets {
			if target.ID != "bark-attention-timely" || target.Provider != "bark" || !target.Enabled {
				continue
			}
			cfg := target.Config
			cfg.DeviceKey, cfg.WebhookURL = strings.TrimSpace(cfg.DeviceKey), strings.TrimSpace(cfg.WebhookURL)
			if cfg.Level != "timeSensitive" {
				return BarkTarget{}, errors.New("Bark P1 预案必须使用 timeSensitive")
			}
			if cfg.DeviceKey == "" && cfg.WebhookURL == "" {
				return BarkTarget{}, errors.New("Bark P1 通道未配置地址")
			}
			return cfg, nil
		}
	}
	return BarkTarget{}, errors.New("Bark P1 预案未启用或不存在")
}

// SendBark returns ambiguous=true when acceptance cannot be established. Never
// retry such requests automatically: APNs/Bark has no exactly-once contract.
// Transport errors are deliberately redacted because URL errors contain keys.
func SendBark(ctx context.Context, client *http.Client, target BarkTarget, title, body string) (ambiguous bool, err error) {
	var req *http.Request
	if strings.HasPrefix(target.WebhookURL, "https://") || strings.HasPrefix(target.WebhookURL, "http://") {
		if !strings.Contains(target.WebhookURL, "{{MSG}}") {
			return false, errors.New("Bark URL 缺少消息模板")
		}
		u, parseErr := url.Parse(strings.ReplaceAll(target.WebhookURL, "{{MSG}}", url.PathEscape(title+"\n"+body)))
		if parseErr != nil || u.Scheme != "https" || u.Host == "" {
			return false, errors.New("Bark URL 无效或非 HTTPS")
		}
		q := u.Query()
		q.Set("level", "timeSensitive")
		q.Set("sound", target.Sound)
		q.Set("group", target.Group)
		q.Del("call")
		u.RawQuery = q.Encode()
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	} else {
		key := target.DeviceKey
		if key == "" {
			key = target.WebhookURL
		}
		if key == "" {
			return false, errors.New("Bark 设备配置为空")
		}
		payload, _ := json.Marshal(map[string]string{"device_key": key, "title": title, "body": body, "level": "timeSensitive", "sound": target.Sound, "group": target.Group})
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, "https://api.day.app/push", bytes.NewReader(payload))
		if err == nil {
			req.Header.Set("Content-Type", "application/json; charset=utf-8")
		}
	}
	if err != nil {
		return false, errors.New("无法构造 Bark 请求")
	}
	// Avoid forwarding notification content or credentials on a redirect.
	bounded := *client
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, sendErr := bounded.Do(req)
	if sendErr != nil {
		return true, errors.New("Bark 送达状态未知（网络错误），不自动重发")
	}
	defer response.Body.Close()
	var result struct {
		Code int `json:"code"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&result)
	if response.StatusCode == http.StatusOK && decodeErr == nil && result.Code == 200 {
		return false, nil
	}
	if decodeErr == nil && result.Code != 0 && result.Code != 200 {
		return false, errors.New("Bark 明确拒绝推送")
	}
	return true, errors.New("Bark 响应未确认送达，不自动重发")
}
