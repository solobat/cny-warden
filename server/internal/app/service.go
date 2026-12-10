package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	portfolioanalysis "github.com/tomasyang/cny-warden/server/internal/analysis"
	"github.com/tomasyang/cny-warden/server/internal/config"
	"github.com/tomasyang/cny-warden/server/internal/domain"
	"github.com/tomasyang/cny-warden/server/internal/provider"
	"github.com/tomasyang/cny-warden/server/internal/storage"
)

type Service struct {
	cfg           config.Config
	logger        *slog.Logger
	store         *storage.Store
	eastMoney     *provider.EastMoney
	sina          *provider.Sina
	tushare       *provider.Tushare
	deepseek      *provider.DeepSeek
	cninfo        *provider.CNInfo
	quoteMu       sync.Mutex
	aiMu          sync.Mutex
	reportAIMu    sync.Mutex
	reportBatchMu sync.Mutex
	marketScanMu  sync.RWMutex
	marketScan    domain.MarketScanStatus
	scheduleMu    sync.RWMutex
	aiNextRun     time.Time
	aiLastRun     time.Time
	aiLastError   string
}

func New(cfg config.Config, logger *slog.Logger, store *storage.Store) *Service {
	client := providerHTTPClient(cfg.RequestTimeout)
	aiClient := providerHTTPClient(cfg.DeepSeekTimeout)
	return &Service{
		cfg: cfg, logger: logger, store: store,
		eastMoney: provider.NewEastMoney(client),
		sina:      provider.NewSina(client),
		tushare:   provider.NewTushare(client, cfg.TushareToken),
		deepseek:  provider.NewDeepSeek(aiClient, cfg.DeepSeekAPIKey, cfg.DeepSeekBaseURL, cfg.DeepSeekModel),
		cninfo:    provider.NewCNInfo(providerHTTPClient(90 * time.Second)),
	}
}

func providerHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 32
	transport.MaxIdleConnsPerHost = 8
	transport.IdleConnTimeout = 90 * time.Second
	return &http.Client{Timeout: timeout, Transport: transport}
}

func (s *Service) StartBackground(ctx context.Context) {
	if s.cfg.PremarketEnabled {
		go s.runPremarketSchedule(ctx)
	}
	go func() {
		prune := func() {
			pruneCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.store.Prune(pruneCtx, time.Now().AddDate(-2, 0, 0), time.Now().Add(-7*24*time.Hour)); err != nil {
				s.logger.Warn("cache retention failed", "error", err)
			}
		}

		prune()
		ticker := time.NewTicker(12 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				prune()
			}
		}
	}()
	if s.cfg.AIDailyEnabled && s.deepseek.Enabled() {
		go s.runDailyAIAnalysis(ctx)
	}
	if s.cfg.MarketScanEnabled && s.deepseek.Enabled() && s.tushare.Enabled() {
		go s.runMarketScanSchedule(ctx)
	}
}

func (s *Service) Health(ctx context.Context) map[string]any {
	stats, err := s.store.Stats(ctx)
	s.scheduleMu.RLock()
	nextRun, lastRun, lastError := s.aiNextRun, s.aiLastRun, s.aiLastError
	s.scheduleMu.RUnlock()
	return map[string]any{
		"service": "cny-warden-api", "ok": err == nil,
		"time": time.Now(), "database": stats, "tushareConfigured": s.tushare.Enabled(),
		"deepseekConfigured": s.deepseek.Enabled(), "deepseekModel": s.deepseek.Model(),
		"aiDailyEnabled": s.cfg.AIDailyEnabled && s.deepseek.Enabled(),
		"aiNextRun":      nextRun, "aiLastRun": lastRun, "aiLastError": lastError,
		"marketScan": s.MarketScanStatus(ctx),
		"premarket":  s.PremarketStatus(ctx),
		"error":      errorText(err),
	}
}

func (s *Service) runDailyAIAnalysis(ctx context.Context) {
	for {
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day(), s.cfg.AIDailyHour, s.cfg.AIDailyMinute, 0, 0, now.Location())
		state, err := s.store.LoadPortfolio(ctx)
		if err == nil && state.Initialized {
			if latest, found, _ := s.loadPortfolioAIAnalysis(ctx, state, true); found {
				s.scheduleMu.Lock()
				s.aiLastRun = latest.GeneratedAt
				s.scheduleMu.Unlock()
				if sameLocalDay(latest.GeneratedAt, now) {
					next = next.Add(24 * time.Hour)
				} else if !now.Before(next) {
					next = now.Add(time.Minute)
				}
			} else if !now.Before(next) {
				next = now.Add(time.Minute)
			}
		} else if !now.Before(next) {
			next = next.Add(24 * time.Hour)
		}
		s.scheduleMu.Lock()
		s.aiNextRun = next
		s.scheduleMu.Unlock()
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		// Quality review runs one bounded request per stock so annual-report
		// evidence is not diluted inside one oversized portfolio prompt.
		runCtx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
		// Use the current cache after acquiring the analysis lock. This coalesces
		// a manual refresh that overlaps the scheduled slot instead of paying for
		// the same evidence twice.
		_, runErr := s.PortfolioAIAnalysis(runCtx, false)
		cancel()
		s.scheduleMu.Lock()
		s.aiLastRun = time.Now()
		s.aiLastError = errorText(runErr)
		s.scheduleMu.Unlock()
		if runErr != nil {
			s.logger.Warn("daily AI portfolio analysis failed", "error", runErr)
		} else {
			s.logger.Info("daily AI portfolio analysis completed")
		}
		refreshCtx, refreshCancel := context.WithTimeout(ctx, 30*time.Minute)
		s.refreshMissingReportAnalyses(refreshCtx)
		refreshCancel()
	}
}

func sameLocalDay(a, b time.Time) bool {
	a = a.In(b.Location())
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

func (s *Service) Quotes(ctx context.Context, requested []domain.InstrumentRequest, force bool) domain.QuoteResponse {
	s.quoteMu.Lock()
	defer s.quoteMu.Unlock()

	now := time.Now()
	response := domain.QuoteResponse{Items: []domain.Quote{}, Errors: []domain.QuoteError{}, GeneratedAt: now}
	unique := make(map[string]domain.InstrumentRequest, len(requested))
	order := make([]string, 0, len(requested))
	for _, item := range requested {
		item.Code = strings.ToUpper(strings.TrimSpace(item.Code))
		item.Type = strings.ToLower(strings.TrimSpace(item.Type))
		if item.Code == "" {
			continue
		}
		if item.Type == "" {
			item.Type = "stock"
		}
		id := domain.InstrumentID(item.Code, item.Type)
		if _, exists := unique[id]; !exists {
			unique[id] = item
			order = append(order, id)
		}
	}

	result := make(map[string]domain.Quote, len(unique))
	stocks := make([]domain.InstrumentRequest, 0)
	funds := make([]domain.InstrumentRequest, 0)
	for id, item := range unique {
		if item.Type == "cash" {
			result[id] = domain.Quote{InstrumentID: id, Code: item.Code, AssetType: "cash", Price: 1, PriceKind: "fixed", Source: "local", AsOf: now, FetchedAt: now}
			continue
		}
		cached, found, err := s.store.LatestQuote(ctx, id)
		if err != nil {
			s.logger.Warn("read quote cache failed", "instrument", id, "error", err)
		}
		ttl := s.cfg.StockCacheTTL
		if item.Type == "fund" {
			ttl = s.cfg.FundCacheTTL
		}
		fresh := found && time.Since(cached.FetchedAt) < ttl
		if fresh && (!force || item.Type == "fund") {
			cached.Stale = false
			cached.StaleReason = ""
			result[id] = cached
			continue
		}
		if item.Type == "fund" {
			funds = append(funds, item)
		} else {
			stocks = append(stocks, item)
		}
	}

	if len(stocks) > 0 {
		quotes, err := s.eastMoney.StockQuotes(ctx, stocks)
		if err != nil {
			s.logger.Warn("eastmoney stock batch failed; using sina", "error", err)
			quotes, err = s.sina.StockQuotes(ctx, stocks)
		}
		if err != nil {
			for _, item := range stocks {
				s.useStaleOrError(ctx, result, &response, item, err)
			}
		} else {
			for _, item := range stocks {
				code := domain.NormalizeCode(strings.ToUpper(item.Code))
				quote, ok := quotes[code]
				if !ok {
					s.useStaleOrError(ctx, result, &response, item, errors.New("批量行情未包含该标的"))
					continue
				}
				result[quote.InstrumentID] = quote
				if err := s.store.SaveQuote(ctx, quote); err != nil {
					s.logger.Warn("save quote failed", "instrument", quote.InstrumentID, "error", err)
				}
			}
		}
	}

	if len(funds) > 0 {
		type fundResult struct {
			item  domain.InstrumentRequest
			quote domain.Quote
			err   error
		}
		results := make(chan fundResult, len(funds))
		semaphore := make(chan struct{}, s.cfg.MaxConcurrency)
		var wait sync.WaitGroup
		for _, item := range funds {
			wait.Add(1)
			go func(item domain.InstrumentRequest) {
				defer wait.Done()
				select {
				case semaphore <- struct{}{}:
					defer func() { <-semaphore }()
				case <-ctx.Done():
					results <- fundResult{item: item, err: ctx.Err()}
					return
				}
				quote, err := s.eastMoney.FundQuote(ctx, item)
				results <- fundResult{item: item, quote: quote, err: err}
			}(item)
		}
		wait.Wait()
		close(results)
		for entry := range results {
			if entry.err != nil {
				s.useStaleOrError(ctx, result, &response, entry.item, entry.err)
				continue
			}
			result[entry.quote.InstrumentID] = entry.quote
			if err := s.store.SaveQuote(ctx, entry.quote); err != nil {
				s.logger.Warn("save fund nav failed", "instrument", entry.quote.InstrumentID, "error", err)
			}
		}
	}

	for _, id := range order {
		if quote, ok := result[id]; ok {
			response.Items = append(response.Items, quote)
		}
	}
	return response
}

func (s *Service) useStaleOrError(ctx context.Context, result map[string]domain.Quote, response *domain.QuoteResponse, item domain.InstrumentRequest, cause error) {
	id := domain.InstrumentID(item.Code, item.Type)
	cached, found, err := s.store.LatestQuote(ctx, id)
	if err == nil && found {
		cached.Stale = true
		cached.StaleReason = cause.Error()
		result[id] = cached
		return
	}
	response.Errors = append(response.Errors, domain.QuoteError{Code: item.Code, Message: cause.Error()})
}

func (s *Service) Search(ctx context.Context, query string) ([]domain.SearchResult, bool, error) {
	query = strings.TrimSpace(query)
	key := "search:" + strings.ToLower(query)
	if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
		var items []domain.SearchResult
		if json.Unmarshal(payload, &items) == nil {
			return items, true, nil
		}
	}
	items, err := s.eastMoney.Search(ctx, query)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			var stale []domain.SearchResult
			if json.Unmarshal(payload, &stale) == nil {
				return stale, true, nil
			}
		}
		return nil, false, err
	}
	if payload, err := json.Marshal(items); err == nil {
		_ = s.store.PutCache(ctx, key, "eastmoney_search", payload, s.cfg.SearchCacheTTL)
	}
	return items, false, nil
}

func (s *Service) Announcements(ctx context.Context, code string, limit int, force bool) ([]domain.Announcement, bool, error) {
	key := fmt.Sprintf("announcements:%s:%d", domain.NormalizeCode(strings.ToUpper(code)), limit)
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var items []domain.Announcement
			if json.Unmarshal(payload, &items) == nil {
				return items, false, nil
			}
		}
	}
	items, err := s.eastMoney.Announcements(ctx, code, limit)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			var stale []domain.Announcement
			if json.Unmarshal(payload, &stale) == nil {
				return stale, true, nil
			}
		}
		return nil, false, err
	}
	if payload, err := json.Marshal(items); err == nil {
		_ = s.store.PutCache(ctx, key, "eastmoney_announcement", payload, s.cfg.NoticeCacheTTL)
	}
	return items, false, nil
}

func (s *Service) Research(ctx context.Context, code string, force bool) (domain.ResearchBundle, bool, error) {
	key := "research:" + domain.NormalizeCode(strings.ToUpper(code))
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var bundle domain.ResearchBundle
			if json.Unmarshal(payload, &bundle) == nil {
				return bundle, false, nil
			}
		}
	}
	bundle, err := s.tushare.Research(ctx, code)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			var stale domain.ResearchBundle
			if json.Unmarshal(payload, &stale) == nil {
				stale.Warnings = append(stale.Warnings, "当前显示缓存："+err.Error())
				return stale, true, nil
			}
		}
		return domain.ResearchBundle{}, false, err
	}
	if payload, err := json.Marshal(bundle); err == nil {
		_ = s.store.PutCache(ctx, key, "tushare", payload, s.cfg.ResearchCacheTTL)
	}
	return bundle, false, nil
}

func (s *Service) Classifications(ctx context.Context, codes []string, force bool) ([]domain.Classification, bool, error) {
	const key = "classifications:stock_basic:listed"
	var all []domain.Classification
	cached := false
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found && json.Unmarshal(payload, &all) == nil {
			cached = true
		}
	}
	if len(all) == 0 {
		items, err := s.tushare.StockClassifications(ctx)
		if err != nil {
			if payload, found, _, _ := s.store.GetCache(ctx, key, true); found && json.Unmarshal(payload, &all) == nil {
				cached = true
			} else {
				return nil, false, err
			}
		} else {
			all = items
			if payload, err := json.Marshal(items); err == nil {
				_ = s.store.PutCache(ctx, key, "tushare_stock_basic", payload, s.cfg.MetadataCacheTTL)
			}
		}
	}
	wanted := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		if value := domain.NormalizeCode(code); value != "" {
			wanted[value] = struct{}{}
		}
	}
	result := make([]domain.Classification, 0, len(wanted))
	for _, item := range all {
		if _, ok := wanted[item.Code]; ok {
			result = append(result, item)
		}
	}
	return result, cached, nil
}

func (s *Service) Valuations(ctx context.Context, codes []string, force bool) ([]domain.ValuationAssessment, []domain.QuoteError) {
	unique := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, raw := range codes {
		code := domain.NormalizeCode(raw)
		if code == "" {
			continue
		}
		if _, ok := seen[code]; !ok {
			seen[code] = struct{}{}
			unique = append(unique, code)
		}
	}
	type result struct {
		code string
		item domain.ValuationAssessment
		err  error
	}
	results := make(chan result, len(unique))
	semaphore := make(chan struct{}, s.cfg.MaxConcurrency)
	var wait sync.WaitGroup
	for _, code := range unique {
		wait.Add(1)
		go func(code string) {
			defer wait.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				results <- result{code: code, err: ctx.Err()}
				return
			}
			item, err := s.valuation(ctx, code, force)
			results <- result{code: code, item: item, err: err}
		}(code)
	}
	wait.Wait()
	close(results)
	byCode := make(map[string]domain.ValuationAssessment, len(unique))
	errorsByCode := make(map[string]error)
	for entry := range results {
		if entry.err != nil {
			errorsByCode[entry.code] = entry.err
		} else {
			byCode[entry.code] = entry.item
		}
	}
	items := make([]domain.ValuationAssessment, 0, len(byCode))
	itemErrors := make([]domain.QuoteError, 0, len(errorsByCode))
	for _, code := range unique {
		if item, ok := byCode[code]; ok {
			items = append(items, item)
		} else if err := errorsByCode[code]; err != nil {
			itemErrors = append(itemErrors, domain.QuoteError{Code: code, Message: err.Error()})
		}
	}
	return items, itemErrors
}

func (s *Service) valuation(ctx context.Context, code string, force bool) (domain.ValuationAssessment, error) {
	key := "valuation:" + code
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var item domain.ValuationAssessment
			if json.Unmarshal(payload, &item) == nil {
				return item, nil
			}
		}
	}
	item, err := s.tushare.ValuationAssessment(ctx, code)
	if err != nil {
		if payload, found, _, _ := s.store.GetCache(ctx, key, true); found {
			var stale domain.ValuationAssessment
			if json.Unmarshal(payload, &stale) == nil {
				stale.Warning = "当前显示缓存：" + err.Error()
				return stale, nil
			}
		}
		return domain.ValuationAssessment{}, err
	}
	if payload, err := json.Marshal(item); err == nil {
		_ = s.store.PutCache(ctx, key, "tushare_daily_basic_history", payload, s.cfg.ResearchCacheTTL)
	}
	return item, nil
}

func (s *Service) QuoteHistory(ctx context.Context, instrumentID string, limit int) ([]domain.HistoryPoint, error) {
	return s.store.QuoteHistory(ctx, strings.TrimSpace(instrumentID), limit)
}

func (s *Service) SavePortfolioSnapshot(ctx context.Context, snapshot domain.PortfolioSnapshot) error {
	return s.store.SavePortfolioSnapshot(ctx, snapshot)
}

func (s *Service) Portfolio(ctx context.Context) (domain.PortfolioState, error) {
	return s.store.LoadPortfolio(ctx)
}

func (s *Service) PortfolioAdvice(ctx context.Context, force bool) (domain.PortfolioAdvice, error) {
	state, err := s.store.LoadPortfolio(ctx)
	if err != nil {
		return domain.PortfolioAdvice{}, err
	}
	return s.portfolioAdviceForState(ctx, state, force), nil
}

func (s *Service) portfolioAdviceForState(ctx context.Context, state domain.PortfolioState, force bool) domain.PortfolioAdvice {
	codes := make([]string, 0, len(state.Investments))
	for _, holding := range state.Investments {
		if holding.Type == "stock" && domain.NormalizeCode(holding.Code) != "" {
			codes = append(codes, holding.Code)
		}
	}
	valuations, valuationErrors := s.Valuations(ctx, codes, force)
	byCode := make(map[string]domain.ValuationAssessment, len(valuations))
	for _, item := range valuations {
		byCode[domain.NormalizeCode(item.Code)] = item
	}
	return portfolioanalysis.PortfolioAdvice(state, byCode, valuationErrors, time.Now())
}

// Reading an AI cache must stay local and must not reuse cached trading amounts.
func (s *Service) cachedPortfolioAdvice(ctx context.Context, state domain.PortfolioState) domain.PortfolioAdvice {
	byCode := map[string]domain.ValuationAssessment{}
	for _, holding := range state.Investments {
		if holding.Type != "stock" {
			continue
		}
		code := domain.NormalizeCode(holding.Code)
		payload, found, expired, err := s.store.GetCache(ctx, "valuation:"+code, true)
		var valuation domain.ValuationAssessment
		if err == nil && found && json.Unmarshal(payload, &valuation) == nil {
			if expired {
				valuation.Warning = "估值缓存已过期，需刷新后再核验"
			}
			byCode[code] = valuation
		}
	}
	return portfolioanalysis.PortfolioAdvice(state, byCode, nil, time.Now())
}

func (s *Service) SavePortfolio(ctx context.Context, investments []domain.PortfolioHolding) (domain.PortfolioState, error) {
	return s.store.SavePortfolio(ctx, investments)
}

func (s *Service) PortfolioHistory(ctx context.Context, limit int) ([]domain.PortfolioSnapshot, error) {
	return s.store.PortfolioHistory(ctx, limit)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
