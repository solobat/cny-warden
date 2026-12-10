package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/app"
	"github.com/tomasyang/cny-warden/server/internal/config"
	"github.com/tomasyang/cny-warden/server/internal/domain"
)

type Router struct {
	cfg     config.Config
	service *app.Service
}

func NewRouter(cfg config.Config, service *app.Service) http.Handler {
	return &Router{cfg: cfg, service: service}
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Method == http.MethodOptions {
		if !r.applyCORS(w, req) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !r.applyCORS(w, req) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
		return
	}
	if r.cfg.APIKey != "" && req.Header.Get("X-CNY-Warden-Key") != r.cfg.APIKey {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	requestTimeout := 25 * time.Second
	if strings.HasPrefix(req.URL.Path, "/api/v1/portfolio/ai-analysis") {
		requestTimeout = 40 * time.Minute
	} else if strings.HasPrefix(req.URL.Path, "/api/v1/report-analysis") {
		requestTimeout = 5 * time.Minute
	}
	if strings.HasPrefix(req.URL.Path, "/api/v1/market") {
		requestTimeout = 90 * time.Second
	}
	if req.URL.Path == "/api/v1/notifications/premarket/preview" {
		requestTimeout = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(req.Context(), requestTimeout)
	defer cancel()

	switch {
	case req.Method == http.MethodGet && req.URL.Path == "/healthz":
		writeJSON(w, http.StatusOK, r.service.Health(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/notifications/premarket":
		writeJSON(w, http.StatusOK, r.service.PremarketStatus(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/notifications/premarket/preview":
		preview, err := r.service.PremarketPreview(ctx)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "盘前预览数据不可用"})
			return
		}
		writeJSON(w, http.StatusOK, preview)
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/notifications/premarket/test":
		if err := r.service.TestPremarketBark(ctx); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/quotes":
		r.handleQuotes(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/search":
		r.handleSearch(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/announcements":
		r.handleAnnouncements(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/research":
		r.handleResearch(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/quality-evidence":
		r.handleQualityEvidence(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/reports":
		r.handleReports(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/report-analysis/latest":
		r.handleLatestFinancialReportAnalysis(w, req.WithContext(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/report-analysis":
		r.handleFinancialReportAnalysis(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/market/stocks":
		r.handleMarketStocks(w, req.WithContext(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/market/refresh":
		r.handleMarketRefresh(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/market/scan/status":
		writeJSON(w, http.StatusOK, r.service.MarketScanStatus(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/market/scan":
		r.handleMarketScan(w, req.WithContext(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/classifications":
		r.handleClassifications(w, req.WithContext(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/valuations":
		r.handleValuations(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/history":
		r.handleHistory(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/portfolio":
		r.handlePortfolio(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/portfolio/advice":
		r.handlePortfolioAdvice(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/portfolio/ai-analysis/latest":
		r.handleLatestPortfolioAIAnalysis(w, req.WithContext(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/portfolio/ai-analysis":
		r.handlePortfolioAIAnalysis(w, req.WithContext(ctx))
	case req.Method == http.MethodPut && req.URL.Path == "/api/v1/portfolio":
		r.handleSavePortfolio(w, req.WithContext(ctx))
	case req.Method == http.MethodGet && req.URL.Path == "/api/v1/portfolio/snapshots":
		r.handlePortfolioHistory(w, req.WithContext(ctx))
	case req.Method == http.MethodPost && req.URL.Path == "/api/v1/portfolio/snapshots":
		r.handlePortfolioSnapshot(w, req.WithContext(ctx))
	case req.Method != http.MethodGet && req.Method != http.MethodPost:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func (r *Router) handleMarketStocks(w http.ResponseWriter, req *http.Request) {
	query := app.MarketQuery{
		Search: req.URL.Query().Get("q"), Market: req.URL.Query().Get("market"),
		Industry: req.URL.Query().Get("industry"), Grade: strings.ToUpper(req.URL.Query().Get("grade")),
		StateCapital: req.URL.Query().Get("stateCapital"),
		Sort:         req.URL.Query().Get("sort"), Direction: req.URL.Query().Get("direction"),
		Page:     parseInt(req.URL.Query().Get("page"), 1, 1, 10000),
		PageSize: parseInt(req.URL.Query().Get("pageSize"), 50, 10, 200),
	}
	page, err := r.service.MarketStocks(req.Context(), query, req.URL.Query().Get("force") == "true")
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (r *Router) handleMarketRefresh(w http.ResponseWriter, req *http.Request) {
	page, err := r.service.MarketStocks(req.Context(), app.MarketQuery{Page: 1, PageSize: 50}, true)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (r *Router) handleMarketScan(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Force bool `json:"force"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 16<<10))
	if err := decoder.Decode(&body); err != nil && err.Error() != "EOF" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := r.service.TriggerMarketScan(body.Force); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, r.service.MarketScanStatus(req.Context()))
}

func (r *Router) handleLatestFinancialReportAnalysis(w http.ResponseWriter, req *http.Request) {
	code := strings.TrimSpace(req.URL.Query().Get("code"))
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}
	analysis, found, err := r.service.LatestFinancialReportAnalysis(req.Context(), code)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available": found, "configured": r.service.DeepSeekConfigured(), "analysis": valueOrNil(found, analysis),
	})
}

func (r *Router) handleFinancialReportAnalysis(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Code  string `json:"code"`
		Force bool   `json:"force"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 16<<10))
	if err := decoder.Decode(&body); err != nil || strings.TrimSpace(body.Code) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}
	analysis, err := r.service.FinancialReportAnalysis(req.Context(), body.Code, body.Force)
	if err != nil {
		status := http.StatusBadGateway
		if !r.service.DeepSeekConfigured() {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, analysis)
}

func (r *Router) handleReports(w http.ResponseWriter, req *http.Request) {
	code := strings.TrimSpace(req.URL.Query().Get("code"))
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}
	items, stale, err := r.service.Reports(req.Context(), code, parseInt(req.URL.Query().Get("limit"), 12, 1, 30), req.URL.Query().Get("force") == "true")
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "stale": stale})
}

func (r *Router) handleLatestPortfolioAIAnalysis(w http.ResponseWriter, req *http.Request) {
	analysis, found, err := r.service.LatestPortfolioAIAnalysis(req.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available":  found,
		"configured": r.service.DeepSeekConfigured(),
		"analysis":   valueOrNil(found, analysis),
	})
}

func (r *Router) handlePortfolioAIAnalysis(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Force bool `json:"force"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 16<<10))
	if err := decoder.Decode(&body); err != nil && err.Error() != "EOF" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	analysis, err := r.service.PortfolioAIAnalysis(req.Context(), body.Force)
	if err != nil {
		status := http.StatusBadGateway
		if !r.service.DeepSeekConfigured() {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, analysis)
}

func valueOrNil[T any](ok bool, value T) any {
	if !ok {
		return nil
	}
	return value
}

func (r *Router) handlePortfolioAdvice(w http.ResponseWriter, req *http.Request) {
	advice, err := r.service.PortfolioAdvice(req.Context(), req.URL.Query().Get("force") == "true")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, advice)
}

func (r *Router) handlePortfolio(w http.ResponseWriter, req *http.Request) {
	state, err := r.service.Portfolio(req.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (r *Router) handleSavePortfolio(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Investments []domain.PortfolioHolding `json:"investments"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4<<20))
	if err := decoder.Decode(&body); err != nil || body.Investments == nil || len(body.Investments) > 2000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "investments must be an array with at most 2000 items"})
		return
	}
	seenIDs := make(map[string]struct{}, len(body.Investments))
	allowedTypes := map[string]bool{"stock": true, "fund": true, "etf": true, "bond": true, "gold": true, "cash": true}
	for index := range body.Investments {
		item := &body.Investments[index]
		item.ID = strings.TrimSpace(item.ID)
		item.Code = strings.ToUpper(strings.TrimSpace(item.Code))
		item.Name = strings.TrimSpace(item.Name)
		item.Type = strings.ToLower(strings.TrimSpace(item.Type))
		if item.ID == "" || len(item.ID) > 120 || item.Code == "" || len(item.Code) > 40 || item.Name == "" || len(item.Name) > 200 || !allowedTypes[item.Type] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid investment at index %d", index)})
			return
		}
		if _, exists := seenIDs[item.ID]; exists {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "investment ids must be unique"})
			return
		}
		seenIDs[item.ID] = struct{}{}
		if invalidPortfolioNumber(item.Amount, 0, math.MaxFloat64) || invalidPortfolioNumber(item.TargetPercentage, 0, 100) || invalidOptionalPortfolioNumber(item.AverageCost) || invalidOptionalPortfolioNumber(item.CurrentPrice) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid numeric value at index %d", index)})
			return
		}
	}
	state, err := r.service.SavePortfolio(req.Context(), body.Investments)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func invalidPortfolioNumber(value, minValue, maxValue float64) bool {
	return math.IsNaN(value) || math.IsInf(value, 0) || value < minValue || value > maxValue
}

func invalidOptionalPortfolioNumber(value *float64) bool {
	return value != nil && invalidPortfolioNumber(*value, 0, math.MaxFloat64)
}

func (r *Router) handleValuations(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Codes []string `json:"codes"`
		Force bool     `json:"force"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 256<<10))
	if err := decoder.Decode(&body); err != nil || len(body.Codes) == 0 || len(body.Codes) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "codes must contain 1-100 items"})
		return
	}
	items, itemErrors := r.service.Valuations(req.Context(), body.Codes, body.Force)
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "errors": itemErrors})
}

func (r *Router) handleClassifications(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Codes []string `json:"codes"`
		Force bool     `json:"force"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 256<<10))
	if err := decoder.Decode(&body); err != nil || len(body.Codes) == 0 || len(body.Codes) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "codes must contain 1-200 items"})
		return
	}
	items, cached, err := r.service.Classifications(req.Context(), body.Codes, body.Force)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "cached": cached})
}

func (r *Router) handlePortfolioSnapshot(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var snapshot domain.PortfolioSnapshot
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 64<<10))
	if err := decoder.Decode(&snapshot); err != nil || snapshot.TotalValue < 0 || snapshot.PositionCount < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid portfolio snapshot"})
		return
	}
	if snapshot.CapturedAt.IsZero() {
		snapshot.CapturedAt = time.Now()
	}
	if err := r.service.SavePortfolioSnapshot(req.Context(), snapshot); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "snapshot": snapshot})
}

func (r *Router) handlePortfolioHistory(w http.ResponseWriter, req *http.Request) {
	items, err := r.service.PortfolioHistory(req.Context(), parseInt(req.URL.Query().Get("limit"), 1000, 1, 10000))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (r *Router) handleHistory(w http.ResponseWriter, req *http.Request) {
	instrumentID := strings.TrimSpace(req.URL.Query().Get("instrumentId"))
	if instrumentID == "" || len(instrumentID) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "instrumentId is required"})
		return
	}
	items, err := r.service.QuoteHistory(req.Context(), instrumentID, parseInt(req.URL.Query().Get("limit"), 240, 1, 2000))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (r *Router) handleQuotes(w http.ResponseWriter, req *http.Request) {
	defer req.Body.Close()
	var body struct {
		Instruments []domain.InstrumentRequest `json:"instruments"`
		Force       bool                       `json:"force"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20))
	if err := decoder.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if len(body.Instruments) == 0 || len(body.Instruments) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "instruments must contain 1-200 items"})
		return
	}
	writeJSON(w, http.StatusOK, r.service.Quotes(req.Context(), body.Instruments, body.Force))
}

func (r *Router) handleSearch(w http.ResponseWriter, req *http.Request) {
	query := strings.TrimSpace(req.URL.Query().Get("q"))
	if query == "" || len(query) > 80 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "q is required"})
		return
	}
	items, cached, err := r.service.Search(req.Context(), query)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "cached": cached})
}

func (r *Router) handleAnnouncements(w http.ResponseWriter, req *http.Request) {
	code := strings.TrimSpace(req.URL.Query().Get("code"))
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}
	limit := parseInt(req.URL.Query().Get("limit"), 12, 1, 50)
	items, stale, err := r.service.Announcements(req.Context(), code, limit, req.URL.Query().Get("force") == "true")
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "stale": stale})
}

func (r *Router) handleResearch(w http.ResponseWriter, req *http.Request) {
	code := strings.TrimSpace(req.URL.Query().Get("code"))
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}
	bundle, stale, err := r.service.Research(req.Context(), code, req.URL.Query().Get("force") == "true")
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": bundle, "stale": stale})
}

func (r *Router) handleQualityEvidence(w http.ResponseWriter, req *http.Request) {
	code := strings.TrimSpace(req.URL.Query().Get("code"))
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code is required"})
		return
	}
	items, warnings, cached := r.service.CompanyQualityEvidence(req.Context(), code, req.URL.Query().Get("force") == "true")
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "warnings": warnings, "cached": cached})
}

func (r *Router) applyCORS(w http.ResponseWriter, req *http.Request) bool {
	origin := strings.TrimSpace(req.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	allowed := false
	for _, pattern := range r.cfg.AllowedOrigins {
		if pattern == origin || (strings.HasSuffix(pattern, "*") && strings.HasPrefix(origin, strings.TrimSuffix(pattern, "*"))) {
			allowed = true
			break
		}
	}
	if !allowed {
		return false
	}
	header := w.Header()
	header.Set("Access-Control-Allow-Origin", origin)
	header.Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
	header.Set("Access-Control-Allow-Headers", "Content-Type, X-CNY-Warden-Key")
	header.Set("Access-Control-Max-Age", "600")
	header.Add("Vary", "Origin")
	return true
}

func parseInt(raw string, fallback, minValue, maxValue int) int {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		fmt.Printf("write json: %v\n", err)
	}
}
