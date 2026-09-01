package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

const marketContextCacheKey = "market:context:v2"

type marketContextCache struct {
	GeneratedAt time.Time               `json:"generatedAt"`
	Evidence    []domain.MarketEvidence `json:"evidence"`
	Warnings    []string                `json:"warnings"`
}

func (s *Service) marketGlobalContext(ctx context.Context, universe domain.MarketUniverse, force bool) ([]domain.MarketEvidence, []string) {
	var cached marketContextCache
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, marketContextCacheKey, false); err == nil && found && json.Unmarshal(payload, &cached) == nil {
			return append(cached.Evidence, marketBreadthEvidence(universe)), cached.Warnings
		}
	}
	macro, warnings := s.tushare.MarketMacroEvidence(ctx)
	news, newsErr := s.eastMoney.MarketNews(ctx, 40)
	if newsErr != nil {
		warnings = append(warnings, "市场快讯不可用："+newsErr.Error())
	} else {
		macro = append(macro, selectMacroNews(news, 16)...)
	}
	cached = marketContextCache{GeneratedAt: time.Now(), Evidence: macro, Warnings: warnings}
	if payload, err := json.Marshal(cached); err == nil {
		_ = s.store.PutCache(ctx, marketContextCacheKey, "tushare_eastmoney_market_context", payload, 12*time.Hour)
	}
	return append(cached.Evidence, marketBreadthEvidence(universe)), warnings
}

func (s *Service) marketAnnouncementEvidence(ctx context.Context, items []domain.MarketStock, force bool) ([]domain.MarketEvidence, error) {
	codes := make([]string, 0, len(items))
	for _, item := range items {
		codes = append(codes, item.Code)
	}
	sum := sha256.Sum256([]byte(strings.Join(codes, ",")))
	key := "market:announcements:" + hex.EncodeToString(sum[:8])
	if !force {
		if payload, found, _, err := s.store.GetCache(ctx, key, false); err == nil && found {
			var evidence []domain.MarketEvidence
			if json.Unmarshal(payload, &evidence) == nil {
				return evidence, nil
			}
		}
	}
	byCode, err := s.eastMoney.AnnouncementsForStocks(ctx, codes, min(100, len(codes)*3))
	if err != nil {
		return nil, err
	}
	evidence := make([]domain.MarketEvidence, 0, len(items)*2)
	for _, code := range codes {
		evidence = append(evidence, byCode[code]...)
	}
	if payload, marshalErr := json.Marshal(evidence); marshalErr == nil {
		_ = s.store.PutCache(ctx, key, "eastmoney_market_announcements", payload, 12*time.Hour)
	}
	return evidence, nil
}

func marketBreadthEvidence(universe domain.MarketUniverse) domain.MarketEvidence {
	advanced, declined, unchanged := 0, 0, 0
	for _, item := range universe.Items {
		switch {
		case item.ChangePercent != nil && *item.ChangePercent > 0:
			advanced++
		case item.ChangePercent != nil && *item.ChangePercent < 0:
			declined++
		default:
			unchanged++
		}
	}
	return domain.MarketEvidence{
		ID: "macro:breadth:" + universe.TradeDate, Type: "macro", Date: universe.TradeDate,
		Title: "百亿以上股票市场宽度", Source: "Tushare daily",
		Summary: fmt.Sprintf("上涨 %d，只；下跌 %d，只；平盘或缺失 %d，只", advanced, declined, unchanged),
	}
}

func selectMacroNews(items []domain.MarketEvidence, limit int) []domain.MarketEvidence {
	keywords := []string{
		"中国", "国务院", "央行", "财政", "货币", "利率", "人民币", "汇率", "政策", "监管",
		"房地产", "地产", "消费", "出口", "进口", "关税", "通胀", "美联储", "原油", "黄金",
		"煤炭", "钢铁", "航运", "芯片", "人工智能", "地缘", "战争", "伊朗", "霍尔木兹",
	}
	result := make([]domain.MarketEvidence, 0, limit)
	for _, item := range items {
		text := item.Title + item.Summary
		matched := false
		for _, keyword := range keywords {
			if strings.Contains(text, keyword) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		result = append(result, item)
		if len(result) == limit {
			break
		}
	}
	return result
}
