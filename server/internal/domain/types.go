package domain

import (
	"strings"
	"time"
)

type InstrumentRequest struct {
	Code string `json:"code"`
	Type string `json:"type"`
}

type Quote struct {
	InstrumentID  string    `json:"instrumentId"`
	Code          string    `json:"code"`
	Name          string    `json:"name,omitempty"`
	AssetType     string    `json:"assetType"`
	Market        string    `json:"market,omitempty"`
	Price         float64   `json:"price"`
	PriceKind     string    `json:"priceKind"`
	Change        float64   `json:"change"`
	ChangePercent float64   `json:"changePercent"`
	Open          float64   `json:"open,omitempty"`
	High          float64   `json:"high,omitempty"`
	Low           float64   `json:"low,omitempty"`
	LastClose     float64   `json:"lastClose,omitempty"`
	Volume        float64   `json:"volume,omitempty"`
	Amount        float64   `json:"amount,omitempty"`
	Source        string    `json:"source"`
	AsOf          time.Time `json:"asOf"`
	FetchedAt     time.Time `json:"fetchedAt"`
	Stale         bool      `json:"stale"`
	StaleReason   string    `json:"staleReason,omitempty"`
}

type QuoteError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type QuoteResponse struct {
	Items       []Quote      `json:"items"`
	Errors      []QuoteError `json:"errors"`
	GeneratedAt time.Time    `json:"generatedAt"`
}

type HistoryPoint struct {
	InstrumentID  string    `json:"instrumentId"`
	PriceKind     string    `json:"priceKind"`
	AsOf          time.Time `json:"asOf"`
	Price         float64   `json:"price"`
	ChangePercent float64   `json:"changePercent"`
	Source        string    `json:"source"`
}

type PortfolioSnapshot struct {
	CapturedAt    time.Time `json:"capturedAt"`
	TotalValue    float64   `json:"totalValue"`
	DayChange     float64   `json:"dayChange"`
	PositionCount int       `json:"positionCount"`
}

type PortfolioHolding struct {
	ID                 string     `json:"id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	Type               string     `json:"type"`
	Amount             float64    `json:"amount"`
	AverageCost        *float64   `json:"averageCost,omitempty"`
	TargetPercentage   float64    `json:"targetPercentage"`
	CurrentPrice       *float64   `json:"currentPrice,omitempty"`
	PriceChange        *float64   `json:"priceChange,omitempty"`
	PriceChangePercent *float64   `json:"priceChangePercent,omitempty"`
	DayHigh            *float64   `json:"dayHigh,omitempty"`
	DayLow             *float64   `json:"dayLow,omitempty"`
	PriceKind          string     `json:"priceKind,omitempty"`
	PriceSource        string     `json:"priceSource,omitempty"`
	PriceStale         bool       `json:"priceStale,omitempty"`
	PriceStaleReason   string     `json:"priceStaleReason,omitempty"`
	LastUpdate         *time.Time `json:"lastUpdate,omitempty"`
	Sector             string     `json:"sector,omitempty"`
	Industry           string     `json:"industry,omitempty"`
}

type PortfolioState struct {
	Investments []PortfolioHolding `json:"investments"`
	Initialized bool               `json:"initialized"`
	Revision    int64              `json:"revision"`
	UpdatedAt   time.Time          `json:"updatedAt,omitempty"`
}

type PortfolioAdviceItem struct {
	InvestmentID                string               `json:"investmentId"`
	Code                        string               `json:"code"`
	Name                        string               `json:"name"`
	AssetType                   string               `json:"assetType"`
	Industry                    string               `json:"industry,omitempty"`
	MarketValue                 float64              `json:"marketValue"`
	ActualWeight                float64              `json:"actualWeight"`
	IndustryWeight              float64              `json:"industryWeight"`
	TargetWeight                float64              `json:"targetWeight"`
	WeightDrift                 float64              `json:"weightDrift"`
	Tolerance                   float64              `json:"tolerance"`
	PositionState               string               `json:"positionState"`
	Valuation                   *ValuationAssessment `json:"valuation,omitempty"`
	Action                      string               `json:"action"`
	ActionLabel                 string               `json:"actionLabel"`
	Urgency                     string               `json:"urgency"`
	Confidence                  string               `json:"confidence"`
	FundamentalStatus           string               `json:"fundamentalStatus"`
	TargetGapValue              *float64             `json:"targetGapValue"`
	BuyEligible                 bool                 `json:"buyEligible"`
	BuyBlockedReasons           []string             `json:"buyBlockedReasons"`
	WeightsReliable             bool                 `json:"weightsReliable"`
	ReferenceAdjustmentValue    float64              `json:"referenceAdjustmentValue"`
	ReferenceAdjustmentQuantity float64              `json:"referenceAdjustmentQuantity"`
	Rationale                   []string             `json:"rationale"`
	EvidenceGaps                []string             `json:"evidenceGaps"`
	Priority                    int                  `json:"priority"`
}

type PortfolioAdviceSummary struct {
	PricesReady               bool    `json:"pricesReady"`
	CashBalance               float64 `json:"cashBalance"`
	CashReserve               float64 `json:"cashReserve"`
	AvailableCash             float64 `json:"availableCash"`
	TotalValue                float64 `json:"totalValue"`
	TargetWeightTotal         float64 `json:"targetWeightTotal"`
	ValuationCoverage         float64 `json:"valuationCoverage"`
	AddCount                  int     `json:"addCount"`
	ResearchCount             int     `json:"researchCount"`
	ReduceCount               int     `json:"reduceCount"`
	HoldCount                 int     `json:"holdCount"`
	WatchCount                int     `json:"watchCount"`
	NeedsDataCount            int     `json:"needsDataCount"`
	ConcentratedIndustryCount int     `json:"concentratedIndustryCount"`
}

type PortfolioAdviceMethodology struct {
	SingleStockAddLimit     float64 `json:"singleStockAddLimit"`
	SingleStockHardLimit    float64 `json:"singleStockHardLimit"`
	CashReserveWeight       float64 `json:"cashReserveWeight"`
	FeeBufferRate           float64 `json:"feeBufferRate"`
	Version                 string  `json:"version"`
	LowValuationCutoff      float64 `json:"lowValuationCutoff"`
	HighValuationCutoff     float64 `json:"highValuationCutoff"`
	MinimumTolerance        float64 `json:"minimumTolerance"`
	MaximumTolerance        float64 `json:"maximumTolerance"`
	TargetToleranceRatio    float64 `json:"targetToleranceRatio"`
	ValuationWindow         string  `json:"valuationWindow"`
	SkillName               string  `json:"skillName"`
	RebalanceWindow         string  `json:"rebalanceWindow"`
	IndustrySoftLimit       float64 `json:"industrySoftLimit"`
	IndustryHardLimit       float64 `json:"industryHardLimit"`
	FundamentalGateRequired bool    `json:"fundamentalGateRequired"`
}

type PortfolioAdvice struct {
	GeneratedAt       time.Time                  `json:"generatedAt"`
	PortfolioRevision int64                      `json:"portfolioRevision"`
	Summary           PortfolioAdviceSummary     `json:"summary"`
	Items             []PortfolioAdviceItem      `json:"items"`
	Warnings          []string                   `json:"warnings"`
	Methodology       PortfolioAdviceMethodology `json:"methodology"`
}

type PortfolioAIItem struct {
	InvestmentID       string             `json:"investmentId"`
	Code               string             `json:"code"`
	Name               string             `json:"name"`
	Action             string             `json:"action"`
	ActionLabel        string             `json:"actionLabel"`
	ThesisStatus       string             `json:"thesisStatus"`
	QualityRating      string             `json:"qualityRating"`
	QualitySummary     string             `json:"qualitySummary"`
	Dimensions         []QualityDimension `json:"dimensions"`
	EvidenceConfidence string             `json:"evidenceConfidence,omitempty"`
	Confidence         string             `json:"confidence"`
	ActualWeight       float64            `json:"actualWeight"`
	TargetWeight       float64            `json:"targetWeight"`
	Industry           string             `json:"industry,omitempty"`
	IndustryWeight     float64            `json:"industryWeight"`
	ValuationZone      string             `json:"valuationZone"`
	ReferenceValue     float64            `json:"referenceAdjustmentValue"`
	TargetGapValue     *float64           `json:"targetGapValue"`
	ResearchBudget     float64            `json:"researchBudget"`
	DecisionReasons    []string           `json:"decisionReasons"`
	WeightsReliable    bool               `json:"weightsReliable"`
	Rationale          []string           `json:"rationale"`
	MissingEvidence    []string           `json:"missingEvidence"`
	ReviewTrigger      string             `json:"reviewTrigger"`
}

type QualityDimension struct {
	Key      string            `json:"key"`
	Label    string            `json:"label"`
	Status   string            `json:"status"`
	Summary  string            `json:"summary"`
	Evidence []QualityEvidence `json:"evidence"`
}

type QualityEvidence struct {
	Fact        string `json:"fact"`
	Direction   string `json:"direction"`
	SourceID    string `json:"sourceId"`
	SourceType  string `json:"sourceType"`
	SourceTitle string `json:"sourceTitle"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	SourceDate  string `json:"sourceDate,omitempty"`
	Page        int    `json:"page,omitempty"`
}

type PortfolioAIAnalysis struct {
	DecisionAsOf          time.Time         `json:"decisionAsOf"`
	GeneratedAt           time.Time         `json:"generatedAt"`
	PortfolioRevision     int64             `json:"portfolioRevision"`
	Provider              string            `json:"provider"`
	Model                 string            `json:"model"`
	Methodology           string            `json:"methodology"`
	Cached                bool              `json:"cached"`
	Stale                 bool              `json:"stale"`
	RiskLevel             string            `json:"riskLevel"`
	Confidence            string            `json:"confidence"`
	Summary               string            `json:"summary"`
	PortfolioObservations []string          `json:"portfolioObservations"`
	Limitations           []string          `json:"limitations"`
	Items                 []PortfolioAIItem `json:"items"`
	Usage                 PortfolioAIUsage  `json:"usage"`
	Disclaimer            string            `json:"disclaimer"`
}

type PortfolioAIUsage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

type SearchResult struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Market   string `json:"market"`
	Sector   string `json:"sector,omitempty"`
	Industry string `json:"industry,omitempty"`
}

type Classification struct {
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Market    string    `json:"market,omitempty"`
	Area      string    `json:"area,omitempty"`
	Sector    string    `json:"sector,omitempty"`
	Industry  string    `json:"industry,omitempty"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ValuationAssessment struct {
	Code          string    `json:"code"`
	TradeDate     string    `json:"tradeDate,omitempty"`
	PETTM         *float64  `json:"peTtm,omitempty"`
	PB            *float64  `json:"pb,omitempty"`
	DividendYield *float64  `json:"dividendYield,omitempty"`
	PEPercentile  *float64  `json:"pePercentile,omitempty"`
	PBPercentile  *float64  `json:"pbPercentile,omitempty"`
	Score         *float64  `json:"score,omitempty"`
	Zone          string    `json:"zone"`
	SampleSize    int       `json:"sampleSize"`
	Warning       string    `json:"warning,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type Announcement struct {
	Date     string `json:"date"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Category string `json:"category,omitempty"`
	Source   string `json:"source"`
}

type ValuationMetrics struct {
	TradeDate        string   `json:"tradeDate"`
	PETTM            *float64 `json:"peTtm,omitempty"`
	PB               *float64 `json:"pb,omitempty"`
	DividendYield    *float64 `json:"dividendYield,omitempty"`
	TurnoverRate     *float64 `json:"turnoverRate,omitempty"`
	VolumeRatio      *float64 `json:"volumeRatio,omitempty"`
	TotalMarketValue *float64 `json:"totalMarketValue,omitempty"`
}

type FinancialMetrics struct {
	ReportDate                 string   `json:"reportDate"`
	AnnouncementDate           string   `json:"announcementDate"`
	EPS                        *float64 `json:"eps,omitempty"`
	ROE                        *float64 `json:"roe,omitempty"`
	GrossMargin                *float64 `json:"grossMargin,omitempty"`
	NetMargin                  *float64 `json:"netMargin,omitempty"`
	RevenueGrowth              *float64 `json:"revenueGrowth,omitempty"`
	ProfitGrowth               *float64 `json:"profitGrowth,omitempty"`
	DebtRatio                  *float64 `json:"debtRatio,omitempty"`
	ROIC                       *float64 `json:"roic,omitempty"`
	OperatingCashFlowPerShare  *float64 `json:"operatingCashFlowPerShare,omitempty"`
	OperatingCashFlowToRevenue *float64 `json:"operatingCashFlowToRevenue,omitempty"`
	FreeCashFlow               *float64 `json:"freeCashFlow,omitempty"`
}

type ResearchBundle struct {
	Valuation        *ValuationMetrics  `json:"valuation,omitempty"`
	Financial        *FinancialMetrics  `json:"financial,omitempty"`
	FinancialHistory []FinancialMetrics `json:"financialHistory"`
	Warnings         []string           `json:"warnings"`
	UpdatedAt        time.Time          `json:"updatedAt"`
}

// CompanyQualitySource is a compact, source-traceable fact bundle used by the
// qualitative portfolio review. Data contains only the fields returned by the
// named upstream API; the language model may summarize it but cannot invent it.
type CompanyQualitySource struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Title  string         `json:"title"`
	Date   string         `json:"date,omitempty"`
	URL    string         `json:"url,omitempty"`
	Source string         `json:"source"`
	Data   map[string]any `json:"data"`
}

type CompanyReport struct {
	ID             string    `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Title          string    `json:"title"`
	ReportType     string    `json:"reportType"`
	DisclosureDate string    `json:"disclosureDate"`
	URL            string    `json:"url"`
	Source         string    `json:"source"`
	IsSummary      bool      `json:"isSummary"`
	FetchedAt      time.Time `json:"fetchedAt"`
}

type FinancialReportAnalysis struct {
	Code             string                   `json:"code"`
	Name             string                   `json:"name"`
	Report           CompanyReport            `json:"report"`
	GeneratedAt      time.Time                `json:"generatedAt"`
	Provider         string                   `json:"provider"`
	Model            string                   `json:"model"`
	Methodology      string                   `json:"methodology"`
	Cached           bool                     `json:"cached"`
	Stale            bool                     `json:"stale"`
	OverallDirection string                   `json:"overallDirection"`
	Confidence       string                   `json:"confidence"`
	ExecutiveSummary string                   `json:"executiveSummary"`
	Scope            FinancialReportScope     `json:"scope"`
	Sections         []FinancialReportSection `json:"sections"`
	RedFlags         []FinancialReportFlag    `json:"redFlags"`
	Questions        []string                 `json:"questions"`
	Limitations      []string                 `json:"limitations"`
	Usage            PortfolioAIUsage         `json:"usage"`
	Disclaimer       string                   `json:"disclaimer"`
}

type MarketLimitDay struct {
	TradeDate     string   `json:"tradeDate"`
	UpLimit       *float64 `json:"upLimit,omitempty"`
	DownLimit     *float64 `json:"downLimit,omitempty"`
	UpPercent     *float64 `json:"upPercent,omitempty"`
	DownPercent   *float64 `json:"downPercent,omitempty"`
	ChangePercent *float64 `json:"changePercent,omitempty"`
	Status        string   `json:"status"`
}

type MarketRegulationEvent struct {
	Kind      string `json:"kind"`
	Date      string `json:"date"`
	EndDate   string `json:"endDate,omitempty"`
	Reason    string `json:"reason"`
	Period    string `json:"period,omitempty"`
	SourceURL string `json:"sourceUrl"`
}
type MarketRegulation struct {
	AsOf      string                  `json:"asOf"`
	Since     string                  `json:"since"`
	CheckedAt time.Time               `json:"checkedAt"`
	Events    []MarketRegulationEvent `json:"events"`
	Warnings  []string                `json:"warnings"`
}
type MarketStock struct {
	TodayLimit *MarketLimitDay `json:"todayLimit,omitempty"`

	Regulation *MarketRegulation `json:"regulation,omitempty"`

	LimitHistory []MarketLimitDay `json:"limitHistory,omitempty"`

	Code                   string               `json:"code"`
	TSCode                 string               `json:"tsCode"`
	Name                   string               `json:"name"`
	Exchange               string               `json:"exchange"`
	Market                 string               `json:"market"`
	Area                   string               `json:"area,omitempty"`
	Industry               string               `json:"industry,omitempty"`
	ListDate               string               `json:"listDate,omitempty"`
	Controller             string               `json:"controller,omitempty"`
	ControllerType         string               `json:"controllerType,omitempty"`
	StateCapitalType       string               `json:"stateCapitalType,omitempty"`
	StateCapitalLabel      string               `json:"stateCapitalLabel,omitempty"`
	TradeDate              string               `json:"tradeDate"`
	Close                  *float64             `json:"close,omitempty"`
	ChangePercent          *float64             `json:"changePercent,omitempty"`
	TurnoverRate           *float64             `json:"turnoverRate,omitempty"`
	VolumeRatio            *float64             `json:"volumeRatio,omitempty"`
	PETTM                  *float64             `json:"peTtm,omitempty"`
	PB                     *float64             `json:"pb,omitempty"`
	PSTTM                  *float64             `json:"psTtm,omitempty"`
	DividendYield          *float64             `json:"dividendYield,omitempty"`
	TotalMarketValue       *float64             `json:"totalMarketValue,omitempty"`
	CirculatingMarketValue *float64             `json:"circulatingMarketValue,omitempty"`
	Amount                 *float64             `json:"amount,omitempty"`
	Financials             []FinancialMetrics   `json:"financials,omitempty"`
	Rating                 *MarketQualityRating `json:"rating,omitempty"`
}

type MarketQualityRating struct {
	Code            string           `json:"code"`
	Grade           string           `json:"grade"`
	Confidence      string           `json:"confidence"`
	ShengjingStatus string           `json:"shengjingStatus"`
	ShengjingStage  string           `json:"shengjingStage"`
	ShengjingReason string           `json:"shengjingReason"`
	ZhangStatus     string           `json:"zhangStatus"`
	EventStatus     string           `json:"eventStatus"`
	MacroStatus     string           `json:"macroStatus"`
	ValuationZone   string           `json:"valuationZone"`
	Summary         string           `json:"summary"`
	PositiveSignals []string         `json:"positiveSignals"`
	RiskSignals     []string         `json:"riskSignals"`
	MissingEvidence []string         `json:"missingEvidence"`
	ContextEvidence []MarketEvidence `json:"contextEvidence"`
	ReviewTrigger   string           `json:"reviewTrigger"`
	FinancialPeriod string           `json:"financialPeriod,omitempty"`
	ContextAsOf     time.Time        `json:"contextAsOf,omitempty"`
	GeneratedAt     time.Time        `json:"generatedAt"`
}

type MarketEvidence struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
	Date    string `json:"date"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	URL     string `json:"url,omitempty"`
	Source  string `json:"source"`
	Impact  string `json:"impact,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type MarketUniverse struct {
	GeneratedAt      time.Time     `json:"generatedAt"`
	TradeDate        string        `json:"tradeDate"`
	Source           string        `json:"source"`
	RawCount         int           `json:"rawCount"`
	ExcludedSmallCap int           `json:"excludedSmallCap"`
	ExcludedST       int           `json:"excludedST"`
	Items            []MarketStock `json:"items"`
}

type MarketScanUsage struct {
	PromptTokens     int     `json:"promptTokens"`
	CompletionTokens int     `json:"completionTokens"`
	TotalTokens      int     `json:"totalTokens"`
	EstimatedCostCNY float64 `json:"estimatedCostCny"`
}

type MarketScanSnapshot struct {
	GeneratedAt time.Time             `json:"generatedAt"`
	CompletedAt time.Time             `json:"completedAt"`
	Model       string                `json:"model"`
	Methodology string                `json:"methodology"`
	TradeDate   string                `json:"tradeDate"`
	Total       int                   `json:"total"`
	Processed   int                   `json:"processed"`
	Ratings     []MarketQualityRating `json:"ratings"`
	Usage       MarketScanUsage       `json:"usage"`
	Warnings    []string              `json:"warnings"`
}

type MarketScanStatus struct {
	Running          bool            `json:"running"`
	Stage            string          `json:"stage"`
	Processed        int             `json:"processed"`
	Total            int             `json:"total"`
	LastRun          time.Time       `json:"lastRun,omitempty"`
	NextRun          time.Time       `json:"nextRun,omitempty"`
	LastError        string          `json:"lastError,omitempty"`
	MonthlyBudgetCNY float64         `json:"monthlyBudgetCny"`
	MonthlySpentCNY  float64         `json:"monthlySpentCny"`
	Usage            MarketScanUsage `json:"usage"`
}

type MarketPage struct {
	Items            []MarketStock    `json:"items"`
	Total            int              `json:"total"`
	Page             int              `json:"page"`
	PageSize         int              `json:"pageSize"`
	TradeDate        string           `json:"tradeDate"`
	GeneratedAt      time.Time        `json:"generatedAt"`
	RawCount         int              `json:"rawCount"`
	ExcludedSmallCap int              `json:"excludedSmallCap"`
	ExcludedST       int              `json:"excludedST"`
	Markets          []string         `json:"markets"`
	Industries       []string         `json:"industries"`
	Scan             MarketScanStatus `json:"scan"`
}

type FinancialReportScope struct {
	Period          string `json:"period"`
	StatementBasis  string `json:"statementBasis"`
	AuditStatus     string `json:"auditStatus"`
	ComparisonBasis string `json:"comparisonBasis"`
}

type FinancialReportSection struct {
	Key      string                    `json:"key"`
	Label    string                    `json:"label"`
	Status   string                    `json:"status"`
	Summary  string                    `json:"summary"`
	Evidence []FinancialReportEvidence `json:"evidence"`
}

type FinancialReportEvidence struct {
	Fact        string `json:"fact"`
	SourceID    string `json:"sourceId"`
	SourceType  string `json:"sourceType"`
	SourceTitle string `json:"sourceTitle"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	SourceDate  string `json:"sourceDate,omitempty"`
	Page        int    `json:"page,omitempty"`
}

type FinancialReportFlag struct {
	Severity    string                    `json:"severity"`
	Title       string                    `json:"title"`
	Explanation string                    `json:"explanation"`
	Evidence    []FinancialReportEvidence `json:"evidence"`
}

func NormalizeCode(code string) string {
	value := strings.ToUpper(strings.TrimSpace(code))
	for _, prefix := range []string{"SH", "SZ", "BJ"} {
		if len(value) >= 2 && value[:2] == prefix {
			value = value[2:]
		}
	}
	if len(value) > 3 {
		suffix := value[len(value)-3:]
		if suffix == ".SH" || suffix == ".SZ" || suffix == ".BJ" {
			value = value[:len(value)-3]
		}
	}
	return value
}

func InstrumentID(code, assetType string) string {
	code = NormalizeCode(code)
	market := MarketFor(code)
	switch assetType {
	case "fund":
		return "CN:FUND:" + code
	case "cash":
		return "CASH"
	default:
		return "CN:" + upper(assetType) + ":" + upper(market) + ":" + code
	}
}

func MarketFor(code string) string {
	code = NormalizeCode(code)
	if len(code) == 0 {
		return ""
	}
	switch code[0] {
	case '5', '6':
		return "sh"
	case '4', '8', '9':
		return "bj"
	default:
		return "sz"
	}
}

func upper(value string) string {
	bytes := []byte(value)
	for i, char := range bytes {
		if char >= 'a' && char <= 'z' {
			bytes[i] = char - 32
		}
	}
	return string(bytes)
}
