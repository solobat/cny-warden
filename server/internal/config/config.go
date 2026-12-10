package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr              string
	DatabasePath      string
	TushareToken      string
	DeepSeekAPIKey    string
	DeepSeekBaseURL   string
	DeepSeekModel     string
	APIKey            string
	AllowedOrigins    []string
	RequestTimeout    time.Duration
	StockCacheTTL     time.Duration
	FundCacheTTL      time.Duration
	SearchCacheTTL    time.Duration
	NoticeCacheTTL    time.Duration
	ResearchCacheTTL  time.Duration
	AIAnalysisTTL     time.Duration
	MetadataCacheTTL  time.Duration
	DeepSeekTimeout   time.Duration
	ReportCacheTTL    time.Duration
	ReportTextTTL     time.Duration
	ReportAnalysisTTL time.Duration
	AIDailyEnabled    bool
	AIDailyHour       int
	AIDailyMinute     int
	MarketScanEnabled bool
	MarketScanHour    int
	MarketScanMinute  int
	MarketScanBudget  float64
	MarketBatchSize   int
	MarketInputPrice  float64
	MarketOutputPrice float64
	MaxConcurrency    int
	LogLevel          slog.Level
	PremarketEnabled  bool
	PremarketHour     int
	PremarketMinute   int
	BarkPlansPath     string
}

func Load() Config {
	dataDir := env("CNY_WARDEN_DATA_DIR", "data")
	return Config{
		Addr:              env("CNY_WARDEN_ADDR", "127.0.0.1:17830"),
		DatabasePath:      env("CNY_WARDEN_DB_PATH", filepath.Join(dataDir, "cny-warden.sqlite")),
		TushareToken:      strings.TrimSpace(os.Getenv("TUSHARE_TOKEN")),
		DeepSeekAPIKey:    strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		DeepSeekBaseURL:   env("DEEPSEEK_BASE_URL", "https://api.deepseek.com/chat/completions"),
		DeepSeekModel:     env("DEEPSEEK_MODEL", "deepseek-v4-flash"),
		APIKey:            strings.TrimSpace(os.Getenv("CNY_WARDEN_API_KEY")),
		AllowedOrigins:    csvEnv("CNY_WARDEN_ALLOWED_ORIGINS", []string{"chrome-extension://*", "http://localhost:5175", "http://127.0.0.1:5175"}),
		RequestTimeout:    durationEnv("CNY_WARDEN_REQUEST_TIMEOUT", 8*time.Second),
		StockCacheTTL:     durationEnv("CNY_WARDEN_STOCK_CACHE_TTL", 30*time.Second),
		FundCacheTTL:      durationEnv("CNY_WARDEN_FUND_CACHE_TTL", 30*time.Minute),
		SearchCacheTTL:    durationEnv("CNY_WARDEN_SEARCH_CACHE_TTL", 15*time.Minute),
		NoticeCacheTTL:    durationEnv("CNY_WARDEN_NOTICE_CACHE_TTL", 10*time.Minute),
		ResearchCacheTTL:  durationEnv("CNY_WARDEN_RESEARCH_CACHE_TTL", 6*time.Hour),
		AIAnalysisTTL:     durationEnv("CNY_WARDEN_AI_ANALYSIS_TTL", 12*time.Hour),
		MetadataCacheTTL:  durationEnv("CNY_WARDEN_METADATA_CACHE_TTL", 7*24*time.Hour),
		DeepSeekTimeout:   durationEnv("DEEPSEEK_TIMEOUT", 4*time.Minute),
		ReportCacheTTL:    durationEnv("CNY_WARDEN_REPORT_CACHE_TTL", 12*time.Hour),
		ReportTextTTL:     durationEnv("CNY_WARDEN_REPORT_TEXT_TTL", 30*24*time.Hour),
		ReportAnalysisTTL: durationEnv("CNY_WARDEN_REPORT_ANALYSIS_TTL", 30*24*time.Hour),
		AIDailyEnabled:    boolEnv("CNY_WARDEN_AI_DAILY_ENABLED", true),
		AIDailyHour:       rangedIntEnv("CNY_WARDEN_AI_DAILY_HOUR", 1, 0, 23),
		AIDailyMinute:     rangedIntEnv("CNY_WARDEN_AI_DAILY_MINUTE", 30, 0, 59),
		MarketScanEnabled: boolEnv("CNY_WARDEN_MARKET_SCAN_ENABLED", true),
		MarketScanHour:    rangedIntEnv("CNY_WARDEN_MARKET_SCAN_HOUR", 2, 0, 23),
		MarketScanMinute:  rangedIntEnv("CNY_WARDEN_MARKET_SCAN_MINUTE", 30, 0, 59),
		MarketScanBudget:  floatEnv("CNY_WARDEN_MARKET_SCAN_MONTHLY_BUDGET_CNY", 160),
		MarketBatchSize:   rangedIntEnv("CNY_WARDEN_MARKET_SCAN_BATCH_SIZE", 50, 10, 50),
		MarketInputPrice:  floatEnv("CNY_WARDEN_DEEPSEEK_INPUT_CNY_PER_MILLION", 1),
		MarketOutputPrice: floatEnv("CNY_WARDEN_DEEPSEEK_OUTPUT_CNY_PER_MILLION", 2),
		MaxConcurrency:    intEnv("CNY_WARDEN_MAX_CONCURRENCY", 4),
		LogLevel:          levelEnv("CNY_WARDEN_LOG_LEVEL", slog.LevelInfo),
		PremarketEnabled:  boolEnv("CNY_WARDEN_PREMARKET_ENABLED", false),
		PremarketHour:     rangedIntEnv("CNY_WARDEN_PREMARKET_HOUR", 9, 0, 9),
		PremarketMinute:   rangedIntEnv("CNY_WARDEN_PREMARKET_MINUTE", 10, 0, 59),
		BarkPlansPath:     strings.TrimSpace(os.Getenv("CNY_WARDEN_BARK_PLANS_PATH")),
	}
}

func floatEnv(key string, fallback float64) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(key)), 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func boolEnv(key string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func rangedIntEnv(key string, fallback, minimum, maximum int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || value < minimum || value > maximum {
		return fallback
	}
	return value
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func csvEnv(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func intEnv(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func levelEnv(key string, fallback slog.Level) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.TrimSpace(os.Getenv(key)))); err != nil {
		return fallback
	}
	return level
}
