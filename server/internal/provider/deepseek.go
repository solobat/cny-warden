package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type DeepSeek struct {
	client  *http.Client
	apiKey  string
	baseURL string
	model   string
}

type DeepSeekUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type deepSeekRequest struct {
	Model          string            `json:"model"`
	Messages       []deepSeekMessage `json:"messages"`
	ResponseFormat map[string]string `json:"response_format"`
	Thinking       map[string]string `json:"thinking,omitempty"`
	Temperature    float64           `json:"temperature"`
	MaxTokens      int               `json:"max_tokens"`
}

type deepSeekMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type deepSeekResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message deepSeekMessage `json:"message"`
	} `json:"choices"`
	Usage DeepSeekUsage `json:"usage"`
}

func NewDeepSeek(client *http.Client, apiKey, baseURL, model string) *DeepSeek {
	return &DeepSeek{
		client:  client,
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: strings.TrimSpace(baseURL),
		model:   strings.TrimSpace(model),
	}
}

func (d *DeepSeek) Enabled() bool {
	return d != nil && d.client != nil && d.apiKey != "" && d.baseURL != "" && d.model != ""
}

func (d *DeepSeek) Model() string {
	if d == nil {
		return ""
	}
	return d.model
}

func (d *DeepSeek) Analyze(ctx context.Context, systemPrompt string, input []byte) ([]byte, string, DeepSeekUsage, error) {
	return d.AnalyzeJSON(ctx, systemPrompt, "请严格根据下面的 json 数据完成组合复核，并只返回非空 json：", input)
}

func (d *DeepSeek) AnalyzeJSON(ctx context.Context, systemPrompt, userInstruction string, input []byte) ([]byte, string, DeepSeekUsage, error) {
	if !d.Enabled() {
		return nil, "", DeepSeekUsage{}, errors.New("DeepSeek API 未配置")
	}
	request := deepSeekRequest{
		Model: d.model,
		Messages: []deepSeekMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: strings.TrimSpace(userInstruction) + "\n" + string(input)},
		},
		ResponseFormat: map[string]string{"type": "json_object"},
		Thinking:       map[string]string{"type": "disabled"},
		Temperature:    0.1,
		MaxTokens:      16000,
	}

	content, model, usage, err := d.complete(ctx, request)
	if err == nil && len(bytes.TrimSpace(content)) > 0 {
		return content, model, usage, nil
	}
	if err != nil {
		return nil, "", DeepSeekUsage{}, err
	}

	request.Messages[1].Content += "\n上一次返回为空；本次必须返回符合示例结构的 json 对象。"
	return d.complete(ctx, request)
}

func (d *DeepSeek) complete(ctx context.Context, payload deepSeekRequest) ([]byte, string, DeepSeekUsage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", DeepSeekUsage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, "", DeepSeekUsage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+d.apiKey)
	req.Header.Set("Content-Type", "application/json")
	response, err := d.client.Do(req)
	if err != nil {
		return nil, "", DeepSeekUsage{}, fmt.Errorf("DeepSeek 请求失败: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return nil, "", DeepSeekUsage{}, fmt.Errorf("DeepSeek 返回 HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	var decoded deepSeekResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&decoded); err != nil {
		return nil, "", DeepSeekUsage{}, fmt.Errorf("解析 DeepSeek 响应: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return nil, decoded.Model, decoded.Usage, errors.New("DeepSeek 响应没有候选结果")
	}
	return []byte(decoded.Choices[0].Message.Content), decoded.Model, decoded.Usage, nil
}
