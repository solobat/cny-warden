package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	portfolioanalysis "github.com/tomasyang/cny-warden/server/internal/analysis"
	"github.com/tomasyang/cny-warden/server/internal/domain"
	"github.com/tomasyang/cny-warden/server/internal/provider"
)

var shanghai = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		panic(err)
	}
	return loc
}()

func premarketWindow(now time.Time, hour, minute int) (start, cutoff time.Time) {
	now = now.In(shanghai)
	start = time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, shanghai)
	cutoff = time.Date(now.Year(), now.Month(), now.Day(), 9, 25, 0, 0, shanghai)
	return
}

func (s *Service) premarketTradingDay(ctx context.Context, now time.Time) (domain.TradingDay, error) {
	date := now.In(shanghai).Format("20060102")
	var days []domain.TradingDay
	payload, found, _, err := s.store.GetCache(ctx, "premarket:calendar", false)
	if err == nil && found && json.Unmarshal(payload, &days) == nil {
		for _, day := range days {
			if day.Date == date {
				return day, nil
			}
		}
	}
	days, err = s.tushare.TradingCalendar(ctx, date, now.In(shanghai).AddDate(0, 0, 35).Format("20060102"))
	if err != nil {
		return domain.TradingDay{}, err
	}
	payload, _ = json.Marshal(days)
	if err = s.store.PutCache(ctx, "premarket:calendar", "tushare_trade_cal", payload, 24*time.Hour); err != nil {
		return domain.TradingDay{}, err
	}
	for _, day := range days {
		if day.Date == date {
			return day, nil
		}
	}
	return domain.TradingDay{}, errors.New("交易日历未覆盖今日，暂停发送")
}

func (s *Service) runPremarketSchedule(ctx context.Context) {
	s.logger.Info("premarket Bark schedule enabled", "timezone", "Asia/Shanghai", "hour", s.cfg.PremarketHour, "minute", s.cfg.PremarketMinute, "level", "timeSensitive")
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		s.premarketTick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) premarketTick(ctx context.Context, now time.Time) {
	start, cutoff := premarketWindow(now, s.cfg.PremarketHour, s.cfg.PremarketMinute)
	if now.Before(start) || !now.Before(cutoff) || !start.Before(cutoff) {
		return
	}
	date := now.In(shanghai).Format("20060102")
	claimed, err := s.store.ClaimPremarketRun(ctx, date, now)
	if err != nil {
		s.logger.Error("claim premarket notification failed")
		return
	}
	if !claimed {
		return
	}
	run, _, err := s.store.PremarketRun(ctx, date)
	if err != nil {
		s.logger.Error("read premarket notification failed")
		return
	}
	finish := func(status, message string) {
		run.Status, run.LastError, run.UpdatedAt = status, message, time.Now()
		// Persist even if request context was cancelled during shutdown.
		saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.store.SavePremarketRun(saveCtx, run); err != nil {
			s.logger.Error("save premarket delivery failed")
		}
		if message != "" {
			s.logger.Warn("premarket notification", "status", status, "detail", message)
		}
	}
	runCtx, cancel := context.WithDeadline(ctx, minTime(now.Add(3*time.Minute), cutoff))
	defer cancel()
	day, err := s.premarketTradingDay(runCtx, now)
	if err != nil {
		finish("failed", "交易日历不可用，暂停发送并等待重试")
		return
	}
	if !day.Open {
		finish("closed", "")
		return
	}
	target, err := provider.LoadP1BarkTarget(s.cfg.BarkPlansPath)
	if err != nil {
		finish("failed", err.Error())
		return
	}
	prepared, err := s.preparePremarket(runCtx, now, day)
	if err != nil {
		// A broken data/model pipeline must not silently look like a hold signal.
		prepared.Title = "[P1] A股盘前 · 数据不足，暂缓操作"
		prepared.Body = "今日 " + date + "：持仓或研究数据无法完成核验，请打开 CNY Warden 检查。今天不依据旧建议加仓或再平衡。"
	}
	run.Title, run.Body = prepared.Title, prepared.Body
	if ctx.Err() != nil {
		finish("failed", "服务停止，尚未发送")
		return
	}
	if !time.Now().Before(cutoff) {
		finish("missed", "已超过 09:25 盘前发送截止，不补发过时操作建议")
		return
	}
	// Commit intent before contacting Bark. A crash after this point never
	// triggers an automatic resend of a potentially accepted push.
	run.Status, run.UpdatedAt, run.LastError = "sending", time.Now(), ""
	if err := s.store.SavePremarketRun(ctx, run); err != nil {
		s.logger.Error("persist premarket send intent failed")
		return
	}
	sendCtx, sendCancel := context.WithDeadline(ctx, cutoff)
	defer sendCancel()
	ambiguous, err := provider.SendBark(sendCtx, providerHTTPClient(12*time.Second), target, run.Title, run.Body)
	if err != nil {
		status := "failed"
		if ambiguous {
			status = "unknown"
		}
		finish(status, err.Error())
		return
	}
	sent := time.Now()
	run.SentAt = &sent
	finish("sent", "")
	s.logger.Info("premarket Bark accepted", "date", date)
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (s *Service) PremarketStatus(ctx context.Context) map[string]any {
	now := time.Now().In(shanghai)
	start, cutoff := premarketWindow(now, s.cfg.PremarketHour, s.cfg.PremarketMinute)
	_, targetErr := provider.LoadP1BarkTarget(s.cfg.BarkPlansPath)
	run, found, err := s.store.PremarketRun(ctx, now.Format("20060102"))
	return map[string]any{"enabled": s.cfg.PremarketEnabled, "timezone": "Asia/Shanghai", "scheduledTime": start.Format("15:04"), "cutoffTime": cutoff.Format("15:04"), "scheduleValid": start.Before(cutoff), "level": "timeSensitive", "barkConfigured": targetErr == nil, "barkError": errorText(targetErr), "calendarConfigured": s.tushare.Enabled(), "today": run, "found": found, "error": errorText(err)}
}

// Preview uses the same preparation pipeline, but never claims or sends a run.
func (s *Service) PremarketPreview(ctx context.Context) (domain.PremarketRun, error) {
	now := time.Now()
	day, err := s.premarketTradingDay(ctx, now)
	if err != nil {
		return domain.PremarketRun{}, err
	}
	if !day.Open {
		return domain.PremarketRun{Date: day.Date, Status: "closed", Title: "今日休市，不发送盘前操作通知"}, nil
	}
	run, err := s.preparePremarket(ctx, now, day)
	run.Status = "preview"
	return run, err
}

func (s *Service) TestPremarketBark(ctx context.Context) error {
	if !s.cfg.PremarketEnabled {
		return errors.New("盘前通知未启用")
	}
	target, err := provider.LoadP1BarkTarget(s.cfg.BarkPlansPath)
	if err != nil {
		return err
	}
	_, err = provider.SendBark(ctx, providerHTTPClient(12*time.Second), target, "[P1] CNY Warden · 盘前通知接入测试", fmt.Sprintf("已启用：A股交易日北京时间 %02d:%02d 发送当日操作建议。休市不发；无交易机会也会给出持有或暂缓结论。此条仅验证 Bark 通道，不是交易建议。", s.cfg.PremarketHour, s.cfg.PremarketMinute))
	return err
}

func (s *Service) preparePremarket(ctx context.Context, now time.Time, day domain.TradingDay) (domain.PremarketRun, error) {
	state, err := s.store.LoadPortfolio(ctx)
	if err != nil {
		return domain.PremarketRun{}, err
	}
	requests, codes := []domain.InstrumentRequest{}, []string{}
	for _, holding := range state.Investments {
		if holding.Type != "cash" {
			requests = append(requests, domain.InstrumentRequest{Code: holding.Code, Type: holding.Type})
		}
		if holding.Type == "stock" {
			codes = append(codes, holding.Code)
		}
	}
	// Use current quotes in a private copy; never rewrite holdings or cash from a
	// scheduled reader. Freshness is based on exchange AsOf, not fetch time.
	quoteCtx, quoteCancel := context.WithTimeout(ctx, 30*time.Second)
	quotes := s.Quotes(quoteCtx, requests, true)
	quoteCancel()
	valueCtx, valueCancel := context.WithTimeout(ctx, 60*time.Second)
	valuations, valuationErrors := s.Valuations(valueCtx, codes, false)
	valueCancel()
	state, err = s.store.LoadPortfolio(ctx)
	if err != nil {
		return domain.PremarketRun{}, err
	}
	if !state.Initialized || len(state.Investments) == 0 {
		return domain.PremarketRun{}, errors.New("后端没有持仓")
	}
	review, found, err := s.loadPortfolioAIAnalysis(ctx, state, true)
	if err != nil || !found {
		review = domain.PortfolioAIAnalysis{Stale: true}
	}
	if review.GeneratedAt.IsZero() || now.Sub(review.GeneratedAt) > 30*time.Hour || review.GeneratedAt.After(now.Add(5*time.Minute)) {
		review.Stale = true
	}
	byQuote := map[string]domain.Quote{}
	for _, quote := range quotes.Items {
		byQuote[quote.InstrumentID] = quote
	}
	for i := range state.Investments {
		holding := &state.Investments[i]
		if holding.Type == "cash" {
			continue
		}
		quote, ok := byQuote[domain.InstrumentID(holding.Code, holding.Type)]
		if !ok {
			holding.PriceStale = true
			continue
		}
		holding.CurrentPrice, holding.LastUpdate = &quote.Price, &quote.AsOf
		holding.PriceStale = quote.Stale || quote.AsOf.In(shanghai).Format("20060102") < day.PreviousDate || quote.AsOf.After(now.Add(5*time.Minute))
	}
	byValuation := map[string]domain.ValuationAssessment{}
	for _, valuation := range valuations {
		if valuation.TradeDate != day.PreviousDate {
			valuation.Warning = "估值未覆盖前一交易日，暂缓新增"
		}
		byValuation[domain.NormalizeCode(valuation.Code)] = valuation
	}
	advice := portfolioanalysis.PortfolioAdvice(state, byValuation, valuationErrors, now)
	applyPortfolioDecisionGuards(&review, advice)
	// Check overnight announcements without starting another expensive model run
	// at the opening bell. An unreviewed disclosure can veto an add, never create it.
	announcementCtx, announcementCancel := context.WithTimeout(ctx, 45*time.Second)
	defer announcementCancel()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i := range review.Items {
		item := &review.Items[i]
		if item.Action != "add" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-announcementCtx.Done():
				item.Action, item.ResearchBudget = "research", 0
				item.DecisionReasons = append(item.DecisionReasons, "盘前公告核验超时")
				return
			}
			announcements, cached, noticeErr := s.Announcements(announcementCtx, item.Code, 20, true)
			reason := ""
			if noticeErr != nil || cached {
				reason = "盘前公告未刷新成功"
			}
			for _, notice := range announcements {
				date := strings.ReplaceAll(notice.Date, "-", "")
				if len(date) < 8 || review.GeneratedAt.IsZero() || date[:8] >= review.GeneratedAt.In(shanghai).Format("20060102") {
					reason = "有新公告或公告日期不明，需核验后再加仓"
					break
				}
			}
			if reason != "" {
				item.Action, item.ResearchBudget = "research", 0
				item.DecisionReasons = append(item.DecisionReasons, reason)
			}
		}()
	}
	wg.Wait()
	// Only price updates may safely change while preparing. Any position/cash/
	// target change invalidates this preview rather than combining two ledgers.
	latest, err := s.store.LoadPortfolio(ctx)
	if err != nil {
		return domain.PremarketRun{}, err
	}
	if portfolioFingerprint(latest.Investments) != portfolioFingerprint(state.Investments) {
		return domain.PremarketRun{}, errors.New("持仓在准备期间发生变化")
	}
	return renderPremarket(now, day, advice, review), nil
}

func renderPremarket(now time.Time, day domain.TradingDay, advice domain.PortfolioAdvice, review domain.PortfolioAIAnalysis) domain.PremarketRun {
	lines := []string{fmt.Sprintf("%s 计划快照｜前一交易日 %s；开盘成交前需重新核价。", now.In(shanghai).Format("01-02 15:04"), day.PreviousDate)}
	adds, risks, pending, holds := []string{}, []string{}, []string{}, []string{}
	base := map[string]domain.PortfolioAdviceItem{}
	for _, item := range advice.Items {
		base[item.InvestmentID] = item
	}
	for _, item := range review.Items {
		if base[item.InvestmentID].AssetType == "cash" {
			continue
		}
		name := item.Name + "(" + item.Code + ")"
		switch item.Action {
		case "add":
			if base[item.InvestmentID].AssetType == "stock" && item.ResearchBudget > 0 && advice.Summary.AvailableCash > 0 && advice.Summary.PricesReady && !review.Stale {
				adds = append(adds, fmt.Sprintf("%s：通过质地/估值门槛，分批加仓待复核额度≤%.0f元", name, item.ResearchBudget))
			} else {
				pending = append(pending, name)
			}
		case "reduce", "exit":
			reason := "风险触发，复核后决定减仓"
			if r := base[item.InvestmentID].Rationale; len(r) > 0 {
				reason = clipRunes(r[0], 32)
			}
			if item.Action == "exit" {
				reason = "投资逻辑破坏信号，优先核验退出条件"
			}
			risks = append(risks, name+"："+reason)
		case "pause", "research":
			pending = append(pending, name)
		default:
			holds = append(holds, name)
		}
	}
	conclusion := "今日继续持有"
	if len(pending) > 0 {
		conclusion = "暂不新增，待复核"
	}
	if len(adds) > 0 {
		conclusion = "有分批加仓候选"
	}
	if len(risks) > 0 {
		conclusion = "优先复核减仓风险"
	}
	if !advice.Summary.PricesReady {
		conclusion = "行情不足，暂缓操作"
		lines = append(lines, "价格或账本不完整：暂停金额与仓位操作，以下风险仅供复核。")
	}
	if review.Stale {
		lines = append(lines, "质地复核缺失或过期：今天不据此加仓；保留确定性风险提示。")
	}
	if !review.GeneratedAt.IsZero() {
		lines = append(lines, "质地复核："+review.GeneratedAt.In(shanghai).Format("01-02 15:04"))
	}
	// Keep cash restrictions ahead of the potentially long security list.
	if advice.Summary.AvailableCash <= 0 {
		lines = append(lines, "账本无可分配现金；计划追加资金未入账前不生成买入额度。")
	} else {
		lines = append(lines, fmt.Sprintf("扣除现金储备后，本轮共享现金预算 %.0f 元。", advice.Summary.AvailableCash))
	}
	for _, risk := range risks {
		lines = append(lines, "风险｜"+risk)
	}
	for _, add := range adds {
		lines = append(lines, "候选｜"+add)
	}
	if len(pending) > 0 {
		lines = append(lines, fmt.Sprintf("暂缓新增/待复核 %d 项：%s", len(pending), strings.Join(pending, "、")))
	}
	if len(holds) > 0 {
		lines = append(lines, fmt.Sprintf("继续持有 %d 项：%s", len(holds), strings.Join(holds, "、")))
	}
	footer := "\n仅新增股票。额度是研究上限；不按成本价机械补仓，不自动下单。完整依据见 CNY Warden。"
	body := strings.Join(lines, "\n")
	// APNs has a 4 KB payload limit. Leave room for JSON, title and Bark fields.
	if len(body) > 2700 {
		for i := range body {
			if i > 2650 {
				body = body[:i]
				break
			}
		}
		body += "\n其余条目见应用。"
	}
	return domain.PremarketRun{Date: day.Date, Title: "[P1] A股盘前 · " + conclusion, Body: body + footer, UpdatedAt: now}
}

func clipRunes(text string, limit int) string {
	chars := []rune(text)
	if len(chars) > limit {
		return string(chars[:limit]) + "…"
	}
	return text
}
