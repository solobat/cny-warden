import type { SearchResult, SecurityType } from "./types";
import type { CompanyAnnouncement, ResearchBundle } from "./tushare";
import type { Investment } from "../store/types";

export type BackendInvestment = Omit<Investment, "lastUpdate"> & {
  lastUpdate?: string;
};

export interface BackendPortfolioState {
  investments: BackendInvestment[];
  initialized: boolean;
  revision: number;
  updatedAt?: string;
}

export interface BackendQuote {
  instrumentId: string;
  code: string;
  name?: string;
  assetType: SecurityType;
  market?: string;
  price: number;
  priceKind: "trade" | "nav" | "fixed";
  change: number;
  changePercent: number;
  open?: number;
  high?: number;
  low?: number;
  lastClose?: number;
  volume?: number;
  amount?: number;
  source: string;
  asOf: string;
  fetchedAt: string;
  stale: boolean;
  staleReason?: string;
}

export interface BackendHistoryPoint {
  instrumentId: string;
  priceKind: "trade" | "nav" | "fixed";
  asOf: string;
  price: number;
  changePercent: number;
  source: string;
}

export interface BackendPortfolioSnapshot {
  capturedAt: string;
  totalValue: number;
  dayChange: number;
  positionCount: number;
}

export interface BackendClassification {
  code: string;
  name: string;
  market?: string;
  area?: string;
  sector?: string;
  industry?: string;
  source: string;
  updatedAt: string;
}

export interface BackendValuationAssessment {
  code: string;
  tradeDate?: string;
  peTtm?: number;
  pb?: number;
  dividendYield?: number;
  pePercentile?: number;
  pbPercentile?: number;
  score?: number;
  zone: "low" | "fair" | "high" | "unknown";
  sampleSize: number;
  warning?: string;
  updatedAt: string;
}

export type BackendAdviceAction =
  | "add"
  | "research"
  | "reduce"
  | "hold"
  | "watch"
  | "set_target";

export interface BackendPortfolioAdviceItem {
  investmentId: string;
  code: string;
  name: string;
  assetType: SecurityType;
  industry?: string;
  marketValue: number;
  actualWeight: number;
  industryWeight: number;
  targetWeight: number;
  weightDrift: number;
  tolerance: number;
  positionState:
    | "overweight"
    | "underweight"
    | "balanced"
    | "unset"
    | "unpriced";
  valuation?: BackendValuationAssessment;
  action: BackendAdviceAction;
  actionLabel: string;
  urgency: "high" | "medium" | "low" | "data";
  confidence: "high" | "medium" | "low";
  fundamentalStatus: "supported" | "unverified" | "broken" | "not_applicable";
  targetGapValue?: number | null;
  buyEligible?: boolean;
  buyBlockedReasons?: string[];
  weightsReliable?: boolean;
  referenceAdjustmentValue: number;
  referenceAdjustmentQuantity: number;
  rationale: string[];
  evidenceGaps: string[];
  priority: number;
}

export interface BackendPortfolioAdvice {
  generatedAt: string;
  portfolioRevision: number;
  summary: {
    pricesReady?: boolean;
    cashBalance?: number;
    cashReserve?: number;
    availableCash?: number;
    totalValue: number;
    targetWeightTotal: number;
    valuationCoverage: number;
    addCount: number;
    researchCount: number;
    reduceCount: number;
    holdCount: number;
    watchCount: number;
    needsDataCount: number;
    concentratedIndustryCount: number;
  };
  items: BackendPortfolioAdviceItem[];
  warnings: string[];
  methodology: {
    version: string;
    lowValuationCutoff: number;
    highValuationCutoff: number;
    minimumTolerance: number;
    maximumTolerance: number;
    targetToleranceRatio: number;
    valuationWindow: string;
    skillName: string;
    rebalanceWindow: string;
    industrySoftLimit: number;
    industryHardLimit: number;
    fundamentalGateRequired: boolean;
    singleStockAddLimit?: number;
    singleStockHardLimit?: number;
    cashReserveWeight?: number;
    feeBufferRate?: number;
  };
}

export type BackendPortfolioAIAction =
  | "research"
  | "add"
  | "hold"
  | "pause"
  | "reduce"
  | "exit";

export interface BackendPortfolioAIItem {
  investmentId: string;
  code: string;
  name: string;
  action: BackendPortfolioAIAction;
  actionLabel: string;
  thesisStatus: "supported" | "uncertain" | "broken" | "not_applicable";
  qualityRating: "A" | "B" | "C" | "D" | "N";
  qualitySummary: string;
  dimensions: BackendQualityDimension[];
  confidence: "low" | "medium" | "high";
  actualWeight: number;
  targetWeight: number;
  industry?: string;
  industryWeight: number;
  valuationZone: "low" | "fair" | "high" | "unknown";
  referenceAdjustmentValue: number;
  targetGapValue?: number | null;
  researchBudget?: number;
  decisionReasons?: string[];
  weightsReliable?: boolean;
  rationale: string[];
  missingEvidence: string[];
  reviewTrigger: string;
}

export interface BackendQualityEvidence {
  fact: string;
  direction: "positive" | "negative" | "neutral";
  sourceId: string;
  sourceType:
    | "financial_metric"
    | "announcement"
    | "periodic_report"
    | "business_composition"
    | "dividend"
    | "pledge"
    | "holder_trade";
  sourceTitle: string;
  sourceUrl?: string;
  sourceDate?: string;
  page?: number;
}

export interface BackendQualityDimension {
  key: "competitive_position" | "growth_engine" | "shareholder_quality";
  label: string;
  status: "supported" | "uncertain" | "broken";
  summary: string;
  evidence: BackendQualityEvidence[];
}

export interface BackendCompanyReport {
  id: string;
  code: string;
  name: string;
  title: string;
  reportType: "annual" | "semiannual" | "q1" | "q3" | "periodic";
  disclosureDate: string;
  url: string;
  source: string;
  isSummary: boolean;
  fetchedAt: string;
}

export type FinancialReportDirection =
  | "improving"
  | "stable"
  | "weakening"
  | "uncertain";

export interface BackendFinancialReportEvidence {
  fact: string;
  sourceId: string;
  sourceType: "periodic_report" | "financial_metric";
  sourceTitle: string;
  sourceUrl?: string;
  sourceDate?: string;
  page?: number;
}

export interface BackendFinancialReportSection {
  key:
    | "strategy_resource_allocation"
    | "operating_asset_quality"
    | "profit_quality"
    | "cash_flow_quality"
    | "capital_structure_risk"
    | "group_structure_governance"
    | "outlook";
  label: string;
  status: "positive" | "neutral" | "negative" | "uncertain";
  summary: string;
  evidence: BackendFinancialReportEvidence[];
}

export interface BackendFinancialReportAnalysis {
  code: string;
  name: string;
  report: BackendCompanyReport;
  generatedAt: string;
  provider: "deepseek";
  model: string;
  methodology: "analyze-zhangxinmin-financial-report";
  cached: boolean;
  stale: boolean;
  overallDirection: FinancialReportDirection;
  confidence: "low" | "medium" | "high";
  executiveSummary: string;
  scope: {
    period: string;
    statementBasis: "consolidated" | "parent_and_consolidated" | "unknown";
    auditStatus: "audited" | "reviewed" | "unaudited" | "unknown";
    comparisonBasis: string;
  };
  sections: BackendFinancialReportSection[];
  redFlags: Array<{
    severity: "low" | "medium" | "high";
    title: string;
    explanation: string;
    evidence: BackendFinancialReportEvidence[];
  }>;
  questions: string[];
  limitations: string[];
  usage: {
    promptTokens: number;
    completionTokens: number;
    totalTokens: number;
  };
  disclaimer: string;
}

export type MarketGrade = "A" | "B" | "C" | "D" | "N";

export interface BackendMarketRating {
  code: string;
  grade: MarketGrade;
  confidence: "low" | "medium" | "high";
  shengjingStatus: "supported" | "uncertain" | "broken";
  shengjingStage:
    | "research_candidate"
    | "evidence_review"
    | "risk_review"
    | "broken"
    | "insufficient";
  shengjingReason: string;
  zhangStatus: "positive" | "neutral" | "negative" | "uncertain";
  eventStatus: "positive" | "neutral" | "negative" | "uncertain";
  macroStatus: "favorable" | "neutral" | "adverse" | "uncertain";
  valuationZone: "low" | "fair" | "high" | "unknown";
  summary: string;
  positiveSignals: string[];
  riskSignals: string[];
  missingEvidence: string[];
  contextEvidence: Array<{
    id: string;
    type: "announcement" | "news" | "macro";
    code?: string;
    date: string;
    title: string;
    summary?: string;
    url?: string;
    source: string;
    impact?: "positive" | "negative" | "neutral";
    reason?: string;
  }>;
  reviewTrigger: string;
  financialPeriod?: string;
  contextAsOf?: string;
  generatedAt: string;
}

export interface BackendMarketLimitDay {
  tradeDate: string;
  upLimit?: number;
  downLimit?: number;
  upPercent?: number;
  downPercent?: number;
  changePercent?: number;
  status:
    | "unknown"
    | "normal"
    | "up"
    | "down"
    | "one_price_up"
    | "one_price_down"
    | "opened_up"
    | "opened_down"
    | "both_touched";
}

export interface BackendMarketRegulation {
  asOf: string;
  since: string;
  checkedAt: string;
  events: {
    kind: string;
    date: string;
    endDate?: string;
    reason: string;
    period?: string;
    sourceUrl: string;
  }[];
  warnings: string[];
}
export interface BackendMarketStock {
  todayLimit?: BackendMarketLimitDay;
  regulation?: BackendMarketRegulation;

  limitHistory?: BackendMarketLimitDay[];
  code: string;
  tsCode: string;
  name: string;
  exchange: "SSE" | "SZSE";
  market: string;
  area?: string;
  industry?: string;
  listDate?: string;
  controller?: string;
  controllerType?: string;
  stateCapitalType?: "central" | "local" | "other";
  stateCapitalLabel?: string;
  tradeDate: string;
  close?: number;
  changePercent?: number;
  turnoverRate?: number;
  volumeRatio?: number;
  peTtm?: number;
  pb?: number;
  psTtm?: number;
  dividendYield?: number;
  totalMarketValue?: number;
  circulatingMarketValue?: number;
  amount?: number;
  rating?: BackendMarketRating;
}

export interface BackendMarketScanStatus {
  running: boolean;
  stage: string;
  processed: number;
  total: number;
  lastRun?: string;
  nextRun?: string;
  lastError?: string;
  monthlyBudgetCny: number;
  monthlySpentCny: number;
  usage: {
    promptTokens: number;
    completionTokens: number;
    totalTokens: number;
    estimatedCostCny: number;
  };
}

export interface BackendMarketPage {
  items: BackendMarketStock[];
  total: number;
  page: number;
  pageSize: number;
  tradeDate: string;
  generatedAt: string;
  rawCount: number;
  excludedSmallCap: number;
  excludedST: number;
  markets: string[];
  industries: string[];
  scan: BackendMarketScanStatus;
}

export interface MarketListQuery {
  q?: string;
  market?: string;
  industry?: string;
  grade?: string;
  stateCapital?: "central" | "local" | "state" | "non_state";
  sort?: "marketValue" | "rating" | "pe" | "pb" | "change" | "dividend";
  direction?: "asc" | "desc";
  page?: number;
  pageSize?: number;
  force?: boolean;
}

export interface BackendPortfolioAIAnalysis {
  decisionAsOf?: string;
  generatedAt: string;
  portfolioRevision: number;
  provider: "deepseek";
  model: string;
  methodology: string;
  cached: boolean;
  stale: boolean;
  riskLevel: "low" | "medium" | "high";
  confidence: "low" | "medium" | "high";
  summary: string;
  portfolioObservations: string[];
  limitations: string[];
  items: BackendPortfolioAIItem[];
  usage: {
    promptTokens: number;
    completionTokens: number;
    totalTokens: number;
  };
  disclaimer: string;
}

export const backendInstrumentId = (code: string, type: SecurityType) => {
  const normalized = code
    .toUpperCase()
    .trim()
    .replace(/^(SH|SZ|BJ)/, "")
    .replace(/\.(SH|SZ|BJ)$/, "");
  if (type === "cash") return "CASH";
  if (type === "fund") return `CN:FUND:${normalized}`;
  const market = /^[56]/.test(normalized)
    ? "SH"
    : /^[489]/.test(normalized)
      ? "BJ"
      : "SZ";
  return `CN:${type.toUpperCase()}:${market}:${normalized}`;
};

interface BackendConfig {
  baseUrl: string;
  apiKey?: string;
  timeoutMs?: number;
}

export class LocalBackendClient {
  private readonly baseUrl: string;
  private readonly apiKey: string;
  private readonly timeoutMs: number;

  constructor(config: BackendConfig) {
    this.baseUrl = config.baseUrl.trim().replace(/\/+$/, "");
    this.apiKey = config.apiKey?.trim() || "";
    this.timeoutMs = config.timeoutMs || 12_000;
  }

  async health(): Promise<{
    ok: boolean;
    tushareConfigured: boolean;
    deepseekConfigured: boolean;
    deepseekModel?: string;
    aiDailyEnabled?: boolean;
    aiNextRun?: string;
    aiLastRun?: string;
    aiLastError?: string;
    database?: Record<string, number>;
  }> {
    return this.request("/healthz");
  }

  async getQuotes(
    instruments: Array<{ code: string; type: SecurityType }>,
    force = false,
  ): Promise<{
    items: BackendQuote[];
    errors: Array<{ code: string; message: string }>;
  }> {
    return this.request("/api/v1/quotes", {
      method: "POST",
      body: JSON.stringify({ instruments, force }),
    });
  }

  async search(query: string): Promise<SearchResult[]> {
    const payload = await this.request<{ items: SearchResult[] }>(
      `/api/v1/search?q=${encodeURIComponent(query)}`,
    );
    return payload.items || [];
  }

  async getAnnouncements(
    code: string,
    limit = 20,
  ): Promise<CompanyAnnouncement[]> {
    const payload = await this.request<{ items: CompanyAnnouncement[] }>(
      `/api/v1/announcements?code=${encodeURIComponent(code)}&limit=${limit}`,
    );
    return payload.items || [];
  }

  async getResearch(code: string): Promise<ResearchBundle> {
    const payload = await this.request<{ data: ResearchBundle }>(
      `/api/v1/research?code=${encodeURIComponent(code)}`,
    );
    return { ...payload.data, updatedAt: new Date(payload.data.updatedAt) };
  }

  async getReports(code: string, limit = 12): Promise<BackendCompanyReport[]> {
    const payload = await this.request<{ items: BackendCompanyReport[] }>(
      `/api/v1/reports?code=${encodeURIComponent(code)}&limit=${limit}`,
    );
    return payload.items || [];
  }

  async getLatestFinancialReportAnalysis(code: string): Promise<{
    available: boolean;
    configured: boolean;
    analysis: BackendFinancialReportAnalysis | null;
  }> {
    return this.request(
      `/api/v1/report-analysis/latest?code=${encodeURIComponent(code)}`,
    );
  }

  async runFinancialReportAnalysis(
    code: string,
    force = false,
  ): Promise<BackendFinancialReportAnalysis> {
    return this.request("/api/v1/report-analysis", {
      method: "POST",
      body: JSON.stringify({ code, force }),
    });
  }

  async getMarketStocks(
    query: MarketListQuery = {},
  ): Promise<BackendMarketPage> {
    const params = new URLSearchParams();
    Object.entries(query).forEach(([key, value]) => {
      if (value !== undefined && value !== "") params.set(key, String(value));
    });
    return this.request<BackendMarketPage>(
      `/api/v1/market/stocks?${params.toString()}`,
    );
  }

  async refreshMarket(): Promise<BackendMarketPage> {
    return this.request<BackendMarketPage>("/api/v1/market/refresh", {
      method: "POST",
      body: "{}",
    });
  }

  async getMarketScanStatus(): Promise<BackendMarketScanStatus> {
    return this.request<BackendMarketScanStatus>("/api/v1/market/scan/status");
  }

  async runMarketScan(force = false): Promise<BackendMarketScanStatus> {
    return this.request<BackendMarketScanStatus>("/api/v1/market/scan", {
      method: "POST",
      body: JSON.stringify({ force }),
    });
  }

  async getClassifications(codes: string[], force = false) {
    const payload = await this.request<{
      items: BackendClassification[];
      cached: boolean;
    }>("/api/v1/classifications", {
      method: "POST",
      body: JSON.stringify({ codes, force }),
    });
    return payload.items || [];
  }

  async getValuations(codes: string[], force = false) {
    return this.request<{
      items: BackendValuationAssessment[];
      errors: Array<{ code: string; message: string }>;
    }>("/api/v1/valuations", {
      method: "POST",
      body: JSON.stringify({ codes, force }),
    });
  }

  async getHistory(
    instrumentId: string,
    limit = 240,
  ): Promise<BackendHistoryPoint[]> {
    const payload = await this.request<{ items: BackendHistoryPoint[] }>(
      `/api/v1/history?instrumentId=${encodeURIComponent(instrumentId)}&limit=${limit}`,
    );
    return payload.items || [];
  }

  async savePortfolioSnapshot(snapshot: BackendPortfolioSnapshot) {
    await this.request("/api/v1/portfolio/snapshots", {
      method: "POST",
      body: JSON.stringify(snapshot),
    });
  }

  async getPortfolioHistory(limit = 1000) {
    const payload = await this.request<{ items: BackendPortfolioSnapshot[] }>(
      `/api/v1/portfolio/snapshots?limit=${limit}`,
    );
    return payload.items || [];
  }

  async getPortfolio(): Promise<BackendPortfolioState> {
    return this.request<BackendPortfolioState>("/api/v1/portfolio");
  }

  async getPortfolioAdvice(force = false): Promise<BackendPortfolioAdvice> {
    return this.request<BackendPortfolioAdvice>(
      `/api/v1/portfolio/advice?force=${force}`,
    );
  }

  async getLatestPortfolioAIAnalysis(): Promise<{
    available: boolean;
    configured: boolean;
    analysis: BackendPortfolioAIAnalysis | null;
  }> {
    return this.request("/api/v1/portfolio/ai-analysis/latest");
  }

  async runPortfolioAIAnalysis(
    force = true,
  ): Promise<BackendPortfolioAIAnalysis> {
    return this.request("/api/v1/portfolio/ai-analysis", {
      method: "POST",
      body: JSON.stringify({ force }),
    });
  }

  async savePortfolio(
    investments: BackendInvestment[],
  ): Promise<BackendPortfolioState> {
    return this.request<BackendPortfolioState>("/api/v1/portfolio", {
      method: "PUT",
      body: JSON.stringify({ investments }),
    });
  }

  private async request<T>(pathname: string, init?: RequestInit): Promise<T> {
    if (!this.baseUrl) throw new Error("本地后端地址未配置");
    const controller = new AbortController();
    const timeout = globalThis.setTimeout(
      () => controller.abort(),
      this.timeoutMs,
    );
    try {
      const response = await fetch(`${this.baseUrl}${pathname}`, {
        ...init,
        signal: controller.signal,
        headers: {
          "Content-Type": "application/json",
          ...(this.apiKey ? { "X-CNY-Warden-Key": this.apiKey } : {}),
          ...(init?.headers || {}),
        },
      });
      const payload = (await response.json().catch(() => ({}))) as T & {
        error?: string;
      };
      if (!response.ok) {
        throw new Error(
          payload.error || `本地后端请求失败（${response.status}）`,
        );
      }
      return payload;
    } catch (reason) {
      if (reason instanceof DOMException && reason.name === "AbortError") {
        throw new Error("本地后端请求超时");
      }
      throw reason;
    } finally {
      globalThis.clearTimeout(timeout);
    }
  }
}
