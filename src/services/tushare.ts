export interface ValuationMetrics {
  tradeDate: string;
  peTtm?: number;
  pb?: number;
  dividendYield?: number;
  turnoverRate?: number;
  volumeRatio?: number;
  totalMarketValue?: number;
}

export interface FinancialMetrics {
  reportDate: string;
  announcementDate: string;
  eps?: number;
  roe?: number;
  grossMargin?: number;
  netMargin?: number;
  revenueGrowth?: number;
  profitGrowth?: number;
  debtRatio?: number;
  roic?: number;
  operatingCashFlowPerShare?: number;
  operatingCashFlowToRevenue?: number;
  freeCashFlow?: number;
}

export interface CompanyAnnouncement {
  date: string;
  title: string;
  url: string;
  category?: string;
  source?: string;
}

export interface ResearchBundle {
  valuation?: ValuationMetrics;
  financial?: FinancialMetrics;
  financialHistory?: FinancialMetrics[];
  announcements: CompanyAnnouncement[];
  warnings: string[];
  updatedAt: Date;
}

interface TushareResponse {
  code: number;
  msg?: string;
  data?: { fields: string[]; items: unknown[][] };
}

const formatDate = (date: Date) => {
  const year = date.getFullYear();
  const month = `${date.getMonth() + 1}`.padStart(2, "0");
  const day = `${date.getDate()}`.padStart(2, "0");
  return `${year}${month}${day}`;
};

const toTsCode = (code: string) => {
  const normalized = code.toUpperCase();
  if (/\.(SH|SZ|BJ|HK)$/.test(normalized)) return normalized;
  if (normalized.startsWith("HK"))
    return `${normalized.slice(2).padStart(5, "0")}.HK`;
  if (/^[489]/.test(normalized)) return `${normalized}.BJ`;
  if (/^[56]/.test(normalized)) return `${normalized}.SH`;
  return `${normalized}.SZ`;
};

const rowsToObjects = (
  response: TushareResponse,
): Record<string, unknown>[] => {
  if (response.code !== 0)
    throw new Error(response.msg || `Tushare 返回错误 ${response.code}`);
  if (!response.data) return [];
  return response.data.items.map((item) =>
    Object.fromEntries(
      response.data!.fields.map((field, index) => [field, item[index]]),
    ),
  );
};

const asNumber = (value: unknown) => {
  const number = Number(value);
  return Number.isFinite(number) ? number : undefined;
};

export class TushareResearchService {
  constructor(private readonly token: string) {}

  private async query(
    apiName: string,
    params: Record<string, string>,
    fields: string,
  ): Promise<Record<string, unknown>[]> {
    if (!this.token.trim()) throw new Error("请先配置 Tushare Token");
    const response = await fetch("https://api.tushare.pro", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        api_name: apiName,
        token: this.token.trim(),
        params,
        fields,
      }),
    });
    if (!response.ok)
      throw new Error(`Tushare 网络请求失败（${response.status}）`);
    return rowsToObjects((await response.json()) as TushareResponse);
  }

  async getResearchBundle(code: string): Promise<ResearchBundle> {
    const tsCode = toTsCode(code);
    if (tsCode.endsWith(".HK")) {
      throw new Error(
        "当前研究面板先支持 A 股；港股仍可使用免费行情源跟踪价格。",
      );
    }

    const end = new Date();
    const start = new Date(end);
    start.setDate(start.getDate() - 45);
    const dateParams = {
      ts_code: tsCode,
      start_date: formatDate(start),
      end_date: formatDate(end),
    };
    const requests = await Promise.allSettled([
      this.query(
        "daily_basic",
        dateParams,
        "ts_code,trade_date,pe_ttm,pb,dv_ttm,turnover_rate,volume_ratio,total_mv",
      ),
      this.query(
        "fina_indicator",
        { ts_code: tsCode },
        "ts_code,ann_date,end_date,eps,roe,roic,grossprofit_margin,netprofit_margin,or_yoy,netprofit_yoy,debt_to_assets,ocfps,ocf_to_or,fcff",
      ),
    ]);

    const warnings: string[] = [];
    const unpack = (index: number, label: string) => {
      const result = requests[index];
      if (result.status === "fulfilled") return result.value;
      warnings.push(
        `${label}：${result.reason instanceof Error ? result.reason.message : "暂不可用"}`,
      );
      return [];
    };

    const valuationRows = unpack(0, "每日指标");
    const financialRows = unpack(1, "财务指标");
    const valuationRow = valuationRows.sort((a, b) =>
      String(b.trade_date).localeCompare(String(a.trade_date)),
    )[0];
    const financialRow = financialRows.sort((a, b) =>
      String(b.end_date).localeCompare(String(a.end_date)),
    )[0];
    const financialHistory = financialRows
      .filter(
        (row, index, all) =>
          row.end_date &&
          all.findIndex((candidate) => candidate.end_date === row.end_date) ===
            index,
      )
      .slice(0, 12)
      .map((row) => ({
        reportDate: String(row.end_date || ""),
        announcementDate: String(row.ann_date || ""),
        eps: asNumber(row.eps),
        roe: asNumber(row.roe),
        roic: asNumber(row.roic),
        grossMargin: asNumber(row.grossprofit_margin),
        netMargin: asNumber(row.netprofit_margin),
        revenueGrowth: asNumber(row.or_yoy),
        profitGrowth: asNumber(row.netprofit_yoy),
        debtRatio: asNumber(row.debt_to_assets),
        operatingCashFlowPerShare: asNumber(row.ocfps),
        operatingCashFlowToRevenue: asNumber(row.ocf_to_or),
        freeCashFlow: asNumber(row.fcff),
      }));

    return {
      valuation: valuationRow
        ? {
            tradeDate: String(valuationRow.trade_date || ""),
            peTtm: asNumber(valuationRow.pe_ttm),
            pb: asNumber(valuationRow.pb),
            dividendYield: asNumber(valuationRow.dv_ttm),
            turnoverRate: asNumber(valuationRow.turnover_rate),
            volumeRatio: asNumber(valuationRow.volume_ratio),
            totalMarketValue: asNumber(valuationRow.total_mv),
          }
        : undefined,
      financial: financialRow
        ? {
            reportDate: String(financialRow.end_date || ""),
            announcementDate: String(financialRow.ann_date || ""),
            eps: asNumber(financialRow.eps),
            roe: asNumber(financialRow.roe),
            grossMargin: asNumber(financialRow.grossprofit_margin),
            netMargin: asNumber(financialRow.netprofit_margin),
            revenueGrowth: asNumber(financialRow.or_yoy),
            profitGrowth: asNumber(financialRow.netprofit_yoy),
            debtRatio: asNumber(financialRow.debt_to_assets),
            roic: asNumber(financialRow.roic),
            operatingCashFlowPerShare: asNumber(financialRow.ocfps),
            operatingCashFlowToRevenue: asNumber(financialRow.ocf_to_or),
            freeCashFlow: asNumber(financialRow.fcff),
          }
        : undefined,
      financialHistory,
      announcements: [],
      warnings,
      updatedAt: new Date(),
    };
  }
}
