import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { useInvestmentStore } from "../../store";
import { useConfigStore } from "../../store/configStore";
import { FreeAnnouncementService } from "../../services/announcements";
import {
  backendInstrumentId,
  BackendCompanyReport,
  BackendFinancialReportAnalysis,
  BackendHistoryPoint,
  BackendPortfolioAIItem,
  LocalBackendClient,
} from "../../services/localBackend";
import { ResearchBundle, TushareResearchService } from "../../services/tushare";

const TYPE_LABELS: Record<string, string> = {
  stock: "股票",
  fund: "基金",
  etf: "ETF",
  bond: "债券",
  gold: "黄金",
  cash: "现金",
};

const money = (value: number, maximumFractionDigits = 2) =>
  `¥${value.toLocaleString("zh-CN", {
    minimumFractionDigits: 2,
    maximumFractionDigits,
  })}`;
const metric = (value: number | undefined, suffix = "") =>
  value == null
    ? "—"
    : `${value.toLocaleString("zh-CN", { maximumFractionDigits: 2 })}${suffix}`;
const dateText = (value: string) =>
  value && value.length === 8
    ? `${value.slice(0, 4)}-${value.slice(4, 6)}-${value.slice(6, 8)}`
    : value;

const reportTypeLabel: Record<string, string> = {
  annual: "年度报告",
  semiannual: "半年度报告",
  q1: "一季报",
  q3: "三季报",
  periodic: "定期报告",
};

const dimensionStatusLabel = {
  supported: "证据支持",
  uncertain: "待验证",
  broken: "存在破坏证据",
} as const;

const reportDirectionLabel = {
  improving: "趋势改善",
  stable: "整体稳定",
  weakening: "趋势转弱",
  uncertain: "结论待验证",
} as const;

const reportSectionStatusLabel = {
  positive: "积极",
  neutral: "中性",
  negative: "需关注",
  uncertain: "材料不足",
} as const;

const auditStatusLabel = {
  audited: "已审计",
  reviewed: "已审阅",
  unaudited: "未经审计",
  unknown: "审计状态未确认",
} as const;

interface SecurityDetailProps {
  investmentId: string;
  onBack: () => void;
  onOpenSettings: () => void;
}

export const SecurityDetail: React.FC<SecurityDetailProps> = ({
  investmentId,
  onBack,
  onOpenSettings,
}) => {
  const { investments } = useInvestmentStore();
  const {
    tushareToken,
    researchProvider,
    backendEnabled,
    backendBaseUrl,
    backendApiKey,
  } = useConfigStore();
  const investment = investments.find((item) => item.id === investmentId);
  const researchCode = investment?.code || "";
  const researchType = investment?.type;
  const hasTushare = researchProvider === "tushare" && !!tushareToken.trim();
  const hasBackend = backendEnabled && !!backendBaseUrl.trim();
  const [bundle, setBundle] = useState<ResearchBundle | null>(null);
  const [priceHistory, setPriceHistory] = useState<BackendHistoryPoint[]>([]);
  const [reports, setReports] = useState<BackendCompanyReport[]>([]);
  const [aiItem, setAIItem] = useState<BackendPortfolioAIItem | null>(null);
  const [aiGeneratedAt, setAIGeneratedAt] = useState("");
  const [reportAnalysis, setReportAnalysis] =
    useState<BackendFinancialReportAnalysis | null>(null);
  const [reportAnalysisLoading, setReportAnalysisLoading] = useState(false);
  const [reportAnalysisError, setReportAnalysisError] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [backendRefreshTick, setBackendRefreshTick] = useState(0);

  useEffect(() => {
    const requestRefresh = () => {
      if (document.visibilityState !== "hidden") {
        setBackendRefreshTick((value) => value + 1);
      }
    };
    window.addEventListener("focus", requestRefresh);
    document.addEventListener("visibilitychange", requestRefresh);
    const timer = window.setInterval(requestRefresh, 5 * 60_000);
    return () => {
      window.removeEventListener("focus", requestRefresh);
      document.removeEventListener("visibilitychange", requestRefresh);
      window.clearInterval(timer);
    };
  }, []);

  const position = useMemo(() => {
    if (!investment) return null;
    const total = investments.reduce((sum, item) => {
      const price = item.type === "cash" ? 1 : item.currentPrice || 0;
      return sum + price * item.amount;
    }, 0);
    const price = investment.type === "cash" ? 1 : investment.currentPrice || 0;
    const value = price * investment.amount;
    const profit =
      investment.averageCost == null
        ? undefined
        : (price - investment.averageCost) * investment.amount;
    return {
      price,
      value,
      profit,
      actualPercentage: total ? (value / total) * 100 : 0,
      dayValueChange: (investment.priceChange || 0) * investment.amount,
    };
  }, [investment, investments]);

  const loadResearch = useCallback(async () => {
    if (!researchCode || !researchType) return;
    const supportsAnnouncements =
      /^\d{6}$/.test(researchCode) && researchType !== "cash";
    const supportsFundamentals = researchType === "stock";
    const backend = hasBackend
      ? new LocalBackendClient({
          baseUrl: backendBaseUrl,
          apiKey: backendApiKey,
        })
      : null;
    const directResearch = () =>
      hasTushare
        ? new TushareResearchService(tushareToken).getResearchBundle(
            researchCode,
          )
        : Promise.reject(new Error("Tushare 未在本机后端或扩展中启用"));
    const directAnnouncements = () =>
      new FreeAnnouncementService().getCompanyAnnouncements(researchCode, 20);
    setLoading(true);
    setError(null);
    try {
      const [researchResult, announcementResult] = await Promise.allSettled([
        supportsFundamentals
          ? backend
            ? backend.getResearch(researchCode).catch(directResearch)
            : directResearch()
          : Promise.resolve<ResearchBundle>({
              announcements: [],
              warnings: ["当前资产类型暂无公司基本面指标。"],
              updatedAt: new Date(),
            }),
        supportsAnnouncements
          ? backend
            ? backend
                .getAnnouncements(researchCode, 20)
                .catch(directAnnouncements)
            : directAnnouncements()
          : Promise.resolve([]),
      ]);

      if (
        researchResult.status === "rejected" &&
        announcementResult.status === "rejected"
      ) {
        throw new Error(
          [researchResult.reason, announcementResult.reason]
            .map((reason) =>
              reason instanceof Error ? reason.message : "数据暂不可用",
            )
            .join("；"),
        );
      }

      const nextBundle: ResearchBundle =
        researchResult.status === "fulfilled"
          ? {
              ...researchResult.value,
              announcements: [],
              warnings: [...researchResult.value.warnings],
            }
          : {
              announcements: [],
              warnings: [
                `研究指标：${
                  researchResult.reason instanceof Error
                    ? researchResult.reason.message
                    : "暂不可用"
                }`,
              ],
              updatedAt: new Date(),
            };

      if (announcementResult.status === "fulfilled") {
        nextBundle.announcements = announcementResult.value.slice(0, 12);
      } else {
        nextBundle.warnings.push(
          `免费公告：${
            announcementResult.reason instanceof Error
              ? announcementResult.reason.message
              : "暂不可用"
          }`,
        );
      }
      setBundle(nextBundle);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "研究数据暂不可用。");
    } finally {
      setLoading(false);
    }
  }, [
    backendApiKey,
    backendBaseUrl,
    hasBackend,
    hasTushare,
    researchCode,
    researchType,
    tushareToken,
  ]);

  useEffect(() => {
    void backendRefreshTick;
    setBundle(null);
    void loadResearch();
  }, [backendRefreshTick, investmentId, loadResearch]);

  useEffect(() => {
    void backendRefreshTick;
    let active = true;
    if (
      !hasBackend ||
      !researchCode ||
      !researchType ||
      researchType === "cash"
    ) {
      setPriceHistory([]);
      return () => {
        active = false;
      };
    }
    new LocalBackendClient({
      baseUrl: backendBaseUrl,
      apiKey: backendApiKey,
    })
      .getHistory(backendInstrumentId(researchCode, researchType), 500)
      .then((items) => {
        if (active)
          setPriceHistory(
            [...items].sort(
              (a, b) => new Date(a.asOf).getTime() - new Date(b.asOf).getTime(),
            ),
          );
      })
      .catch(() => {
        if (active) setPriceHistory([]);
      });
    return () => {
      active = false;
    };
  }, [
    backendApiKey,
    backendBaseUrl,
    backendRefreshTick,
    hasBackend,
    investment?.lastUpdate,
    researchCode,
    researchType,
  ]);

  const runReportAnalysis = useCallback(
    async (force = false) => {
      if (!hasBackend || !investment || investment.type !== "stock") return;
      setReportAnalysisLoading(true);
      setReportAnalysisError("");
      try {
        const analysis = await new LocalBackendClient({
          baseUrl: backendBaseUrl,
          apiKey: backendApiKey,
          timeoutMs: 5 * 60_000,
        }).runFinancialReportAnalysis(investment.code, force);
        setReportAnalysis(analysis);
      } catch (reason) {
        setReportAnalysisError(
          reason instanceof Error ? reason.message : "最近一期财报解读失败。",
        );
      } finally {
        setReportAnalysisLoading(false);
      }
    },
    [backendApiKey, backendBaseUrl, hasBackend, investment],
  );

  useEffect(() => {
    void backendRefreshTick;
    let active = true;
    if (!hasBackend || !investment || investment.type !== "stock") {
      setReports([]);
      setAIItem(null);
      setAIGeneratedAt("");
      setReportAnalysis(null);
      setReportAnalysisError("");
      return () => {
        active = false;
      };
    }
    const backend = new LocalBackendClient({
      baseUrl: backendBaseUrl,
      apiKey: backendApiKey,
      timeoutMs: 30_000,
    });
    void Promise.allSettled([
      backend.getReports(investment.code, 16),
      backend.getLatestPortfolioAIAnalysis(),
      backend.getLatestFinancialReportAnalysis(investment.code),
    ]).then(([reportResult, aiResult, financialReportResult]) => {
      if (!active) return;
      setReports(reportResult.status === "fulfilled" ? reportResult.value : []);
      if (aiResult.status === "fulfilled" && aiResult.value.analysis) {
        setAIItem(
          aiResult.value.analysis.items.find(
            (item) => item.investmentId === investment.id,
          ) || null,
        );
        setAIGeneratedAt(aiResult.value.analysis.generatedAt);
      } else {
        setAIItem(null);
        setAIGeneratedAt("");
      }
      if (
        financialReportResult.status === "fulfilled" &&
        financialReportResult.value.analysis
      ) {
        setReportAnalysis(financialReportResult.value.analysis);
        setReportAnalysisError("");
      } else if (
        financialReportResult.status === "fulfilled" &&
        financialReportResult.value.configured
      ) {
        void runReportAnalysis(false);
      } else if (financialReportResult.status === "rejected") {
        setReportAnalysisError(
          financialReportResult.reason instanceof Error
            ? financialReportResult.reason.message
            : "财报解读缓存暂不可用。",
        );
      }
    });
    return () => {
      active = false;
    };
  }, [
    backendApiKey,
    backendBaseUrl,
    backendRefreshTick,
    hasBackend,
    investment,
    runReportAnalysis,
  ]);

  if (!investment || !position) {
    return (
      <section className="security-detail detail-missing">
        <p>这项持仓已不存在或尚未载入。</p>
        <button type="button" className="secondary-action" onClick={onBack}>
          返回组合总览
        </button>
      </section>
    );
  }

  const changePercent = investment.priceChangePercent || 0;
  const isUp = changePercent >= 0;

  return (
    <section className="security-detail" aria-labelledby="security-title">
      <button type="button" className="detail-back" onClick={onBack}>
        <span aria-hidden="true">←</span> 返回持仓账本
      </button>

      <header className="detail-masthead">
        <div className="detail-identity">
          <div className="section-kicker">SECURITY DOSSIER</div>
          <h2 id="security-title">{investment.name}</h2>
          <p>
            {investment.code} ·{" "}
            {TYPE_LABELS[investment.type] || investment.type}
            {investment.industry || investment.sector
              ? ` · ${investment.industry || investment.sector}`
              : ""}
          </p>
        </div>
        <div className="detail-quote">
          <span>{investment.priceKind === "nav" ? "单位净值" : "最新价"}</span>
          <strong>
            {position.price ? money(position.price, 4) : "待刷新"}
          </strong>
          <small className={isUp ? "up" : "down"}>
            {investment.priceChangePercent == null
              ? "暂无涨跌数据"
              : `${isUp ? "+" : ""}${changePercent.toFixed(2)}% · ${
                  (investment.priceChange || 0) >= 0 ? "+" : ""
                }${money(investment.priceChange || 0, 4)}`}
          </small>
          <small>
            {[
              investment.priceSource,
              investment.lastUpdate
                ? new Date(investment.lastUpdate).toLocaleString("zh-CN", {
                    month: "2-digit",
                    day: "2-digit",
                    hour: "2-digit",
                    minute: "2-digit",
                  })
                : undefined,
              investment.priceStale ? "缓存数据" : undefined,
            ]
              .filter(Boolean)
              .join(" · ")}
          </small>
        </div>
      </header>

      <dl className="detail-position-strip">
        <div>
          <dt>持仓市值</dt>
          <dd>{money(position.value)}</dd>
          <small>组合占比 {position.actualPercentage.toFixed(2)}%</small>
        </div>
        <div>
          <dt>持有份额</dt>
          <dd>
            {investment.amount.toLocaleString("zh-CN", {
              maximumFractionDigits: 4,
            })}
          </dd>
          <small>
            成本价{" "}
            {investment.averageCost == null
              ? "未填写"
              : money(investment.averageCost, 4)}
          </small>
        </div>
        <div>
          <dt>持仓盈亏</dt>
          <dd
            className={
              position.profit == null
                ? undefined
                : position.profit >= 0
                  ? "up"
                  : "down"
            }
          >
            {position.profit == null
              ? "待补成本"
              : `${position.profit >= 0 ? "+" : ""}${money(position.profit)}`}
          </dd>
          <small>
            今日贡献 {position.dayValueChange >= 0 ? "+" : ""}
            {money(position.dayValueChange)}
          </small>
        </div>
        <div>
          <dt>目标权重</dt>
          <dd>{investment.targetPercentage.toFixed(1)}%</dd>
          <small>
            偏差{" "}
            {position.actualPercentage - investment.targetPercentage >= 0
              ? "+"
              : ""}
            {(position.actualPercentage - investment.targetPercentage).toFixed(
              2,
            )}
            %
          </small>
        </div>
      </dl>

      {investment.type === "stock" && (
        <article className="quality-dossier" aria-labelledby="quality-title">
          <header className="quality-dossier-heading">
            <div>
              <div className="section-kicker">QUALITY EVIDENCE</div>
              <h2 id="quality-title">公司质地证据报告</h2>
              <p>
                评级只接受可追溯的多期财务数据与法定报告证据，不把估值高低当作公司质地。
              </p>
            </div>
            <div className="quality-rating-summary">
              <span
                className={`quality-grade grade-${(aiItem?.qualityRating || "c").toLowerCase()}`}
              >
                {aiItem?.qualityRating || "C"}
              </span>
              <div>
                <strong>{aiItem?.actionLabel || "等待每日复核"}</strong>
                <small>
                  {aiGeneratedAt
                    ? new Date(aiGeneratedAt).toLocaleString("zh-CN")
                    : "尚无当前持仓版本的 AI 报告"}
                </small>
              </div>
            </div>
          </header>

          <p className="quality-summary">
            {aiItem?.qualitySummary ||
              "公司质地证据尚未完成多来源结构化验证。每日分析完成后，这里会显示逐项证据与来源。"}
          </p>

          <div className="quality-dimensions">
            {(aiItem?.dimensions || []).map((dimension) => (
              <section
                key={dimension.key}
                className={`quality-dimension status-${dimension.status}`}
              >
                <div className="quality-dimension-title">
                  <h3>{dimension.label}</h3>
                  <span>{dimensionStatusLabel[dimension.status]}</span>
                </div>
                <p>{dimension.summary}</p>
                {dimension.evidence.length ? (
                  <ol>
                    {dimension.evidence.map((evidence, index) => (
                      <li key={`${evidence.sourceId}-${index}`}>
                        <p>{evidence.fact}</p>
                        {evidence.sourceUrl ? (
                          <a
                            href={evidence.sourceUrl}
                            target="_blank"
                            rel="noreferrer"
                          >
                            {evidence.sourceTitle}
                            {evidence.page ? ` · 第 ${evidence.page} 页` : ""}
                            {evidence.sourceDate
                              ? ` · ${dateText(evidence.sourceDate)}`
                              : ""}
                          </a>
                        ) : (
                          <small>
                            {evidence.sourceTitle}
                            {evidence.sourceDate
                              ? ` · ${dateText(evidence.sourceDate)}`
                              : ""}
                          </small>
                        )}
                      </li>
                    ))}
                  </ol>
                ) : (
                  <small>当前没有达到验签要求的证据条目。</small>
                )}
              </section>
            ))}
            {!aiItem?.dimensions.length && (
              <p className="detail-empty-copy">
                DeepSeek
                每日复核后，会分别展示竞争地位、增长来源、股东与资本配置三项结论。
              </p>
            )}
          </div>

          <div className="report-ledger">
            <div className="chart-heading">
              <h3>法定定期报告</h3>
              <span>巨潮资讯 · PDF 原文 · {reports.length} 份</span>
            </div>
            {reports.length ? (
              <ol>
                {reports.map((report) => (
                  <li key={report.id}>
                    <time>{dateText(report.disclosureDate)}</time>
                    <span>{reportTypeLabel[report.reportType]}</span>
                    <a href={report.url} target="_blank" rel="noreferrer">
                      {report.title}
                    </a>
                    <small>{report.isSummary ? "摘要" : "全文"}</small>
                  </li>
                ))}
              </ol>
            ) : (
              <p className="detail-empty-copy">
                暂未取得该股票的法定定期报告目录。
              </p>
            )}
          </div>
        </article>
      )}

      {investment.type === "stock" && (
        <article
          className="financial-report-analysis"
          aria-labelledby="financial-report-title"
        >
          <header className="financial-report-heading">
            <div>
              <div className="section-kicker">STRATEGIC REPORT READING</div>
              <h2 id="financial-report-title">最近一期财报解读</h2>
              <p>
                张新民战略与财务质量框架的程序化适配：从资源配置、资产、利润、现金流与资本结构理解数字背后的经营。
              </p>
            </div>
            <button
              type="button"
              className="secondary-action"
              disabled={reportAnalysisLoading || !hasBackend}
              onClick={() => void runReportAnalysis(true)}
            >
              {reportAnalysisLoading
                ? "DeepSeek 解读中…"
                : reportAnalysis
                  ? "重新解读"
                  : "生成财报解读"}
            </button>
          </header>

          {reportAnalysisError && (
            <div className="notice warning">{reportAnalysisError}</div>
          )}

          {reportAnalysis ? (
            <div className="financial-report-body">
              <div
                className={`financial-report-summary direction-${reportAnalysis.overallDirection}`}
              >
                <div>
                  <span>
                    {reportDirectionLabel[reportAnalysis.overallDirection]}
                  </span>
                  <strong>{reportAnalysis.executiveSummary}</strong>
                </div>
                <dl>
                  <div>
                    <dt>报告</dt>
                    <dd>
                      <a
                        href={reportAnalysis.report.url}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {reportAnalysis.report.title}
                      </a>
                    </dd>
                  </div>
                  <div>
                    <dt>口径</dt>
                    <dd>
                      {reportAnalysis.scope.period || "期间未确认"} ·{" "}
                      {auditStatusLabel[reportAnalysis.scope.auditStatus]}
                    </dd>
                  </div>
                  <div>
                    <dt>比较基础</dt>
                    <dd>{reportAnalysis.scope.comparisonBasis || "未明确"}</dd>
                  </div>
                </dl>
              </div>

              <div className="financial-report-sections">
                {reportAnalysis.sections.map((section) => (
                  <section
                    key={section.key}
                    className={`financial-report-section report-status-${section.status}`}
                  >
                    <header>
                      <h3>{section.label}</h3>
                      <span>{reportSectionStatusLabel[section.status]}</span>
                    </header>
                    <p>{section.summary}</p>
                    {section.evidence.length > 0 && (
                      <details>
                        <summary>
                          查看 {section.evidence.length} 条核验证据
                        </summary>
                        <ol>
                          {section.evidence.map((evidence, index) => (
                            <li key={`${evidence.sourceId}-${index}`}>
                              <p>{evidence.fact}</p>
                              {evidence.sourceUrl ? (
                                <a
                                  href={evidence.sourceUrl}
                                  target="_blank"
                                  rel="noreferrer"
                                >
                                  {evidence.sourceTitle}
                                  {evidence.page
                                    ? ` · 第 ${evidence.page} 页`
                                    : ""}
                                </a>
                              ) : (
                                <small>{evidence.sourceTitle}</small>
                              )}
                            </li>
                          ))}
                        </ol>
                      </details>
                    )}
                  </section>
                ))}
              </div>

              {(reportAnalysis.redFlags.length > 0 ||
                reportAnalysis.questions.length > 0) && (
                <div className="financial-report-followup">
                  <section>
                    <h3>风险线索</h3>
                    {reportAnalysis.redFlags.length ? (
                      <ol>
                        {reportAnalysis.redFlags.map((flag) => (
                          <li key={`${flag.severity}-${flag.title}`}>
                            <span>{flag.severity.toUpperCase()}</span>
                            <div>
                              <strong>{flag.title}</strong>
                              <p>{flag.explanation}</p>
                            </div>
                          </li>
                        ))}
                      </ol>
                    ) : (
                      <p>本次验签后没有保留明确风险项。</p>
                    )}
                  </section>
                  <section>
                    <h3>下期需要回答</h3>
                    <ol>
                      {reportAnalysis.questions.map((question) => (
                        <li key={question}>{question}</li>
                      ))}
                    </ol>
                  </section>
                </div>
              )}

              <details className="financial-report-limitations">
                <summary>查看分析边界</summary>
                <ul>
                  {reportAnalysis.limitations.map((limitation) => (
                    <li key={limitation}>{limitation}</li>
                  ))}
                </ul>
                <p>{reportAnalysis.disclaimer}</p>
              </details>
            </div>
          ) : (
            <p className="financial-report-empty">
              {reportAnalysisLoading
                ? "正在读取最近一期法定报告并核验页码，首次生成可能需要数分钟。"
                : "尚无最近一期财报解读；后端会在每日任务中补齐，也可以立即生成。"}
            </p>
          )}
        </article>
      )}

      <article className="detail-history-panel">
        <div className="chart-heading">
          <h3>{investment.priceKind === "nav" ? "净值历史" : "行情历史"}</h3>
          <span>
            {priceHistory.length
              ? "SQLite 长期留存 · " + priceHistory.length + " 点"
              : "后端开始采集后自动形成曲线"}
          </span>
        </div>
        <div
          className="detail-history-chart"
          role="img"
          aria-label="标的历史价格曲线"
        >
          {priceHistory.length > 1 ? (
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={priceHistory}>
                <defs>
                  <linearGradient
                    id="securityPriceFill"
                    x1="0"
                    y1="0"
                    x2="0"
                    y2="1"
                  >
                    <stop offset="5%" stopColor="#2f6656" stopOpacity={0.24} />
                    <stop offset="95%" stopColor="#2f6656" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="2 4" vertical={false} />
                <XAxis
                  dataKey="asOf"
                  tickFormatter={(value) =>
                    new Date(value).toLocaleDateString("zh-CN", {
                      month: "numeric",
                      day: "numeric",
                    })
                  }
                  minTickGap={30}
                  tick={{ fontSize: 10 }}
                />
                <YAxis
                  domain={["auto", "auto"]}
                  tick={{ fontSize: 10 }}
                  width={58}
                />
                <Tooltip
                  labelFormatter={(value) =>
                    new Date(value).toLocaleString("zh-CN")
                  }
                  formatter={(value: number) => money(value, 4)}
                />
                <Area
                  type="monotone"
                  dataKey="price"
                  name={investment.priceKind === "nav" ? "单位净值" : "价格"}
                  stroke="#2f6656"
                  fill="url(#securityPriceFill)"
                  strokeWidth={2}
                />
              </AreaChart>
            </ResponsiveContainer>
          ) : (
            <p className="chart-empty">
              {priceHistory.length === 1
                ? "已有 1 个数据点，再完成一次跨时间刷新即可绘图。"
                : "本机后端会在每次刷新时保存价格或净值。"}
            </p>
          )}
        </div>
      </article>

      <div className="detail-research-heading">
        <div>
          <div className="section-kicker">FUNDAMENTALS & DISCLOSURE</div>
          <h2>指标与公告</h2>
        </div>
        <div className="detail-research-actions">
          {!hasBackend && !hasTushare && investment.type === "stock" && (
            <button
              type="button"
              className="text-button"
              onClick={onOpenSettings}
            >
              配置 Tushare
            </button>
          )}
          <button
            type="button"
            className="secondary-action"
            onClick={() => void loadResearch()}
            disabled={loading}
          >
            {loading ? "加载中…" : "刷新详情"}
          </button>
        </div>
      </div>

      {error && (
        <div className="notice error" role="alert">
          {error}
        </div>
      )}

      {bundle && (
        <div className="research-content detail-research-content">
          <div className="research-metrics">
            <article>
              <span>PE · TTM</span>
              <strong>{metric(bundle.valuation?.peTtm)}</strong>
              <small>{dateText(bundle.valuation?.tradeDate || "")}</small>
            </article>
            <article>
              <span>PB</span>
              <strong>{metric(bundle.valuation?.pb)}</strong>
              <small>市净率</small>
            </article>
            <article>
              <span>股息率 · TTM</span>
              <strong>{metric(bundle.valuation?.dividendYield, "%")}</strong>
              <small>近十二个月</small>
            </article>
            <article>
              <span>换手率</span>
              <strong>{metric(bundle.valuation?.turnoverRate, "%")}</strong>
              <small>量比 {metric(bundle.valuation?.volumeRatio)}</small>
            </article>
            <article>
              <span>ROE</span>
              <strong>{metric(bundle.financial?.roe, "%")}</strong>
              <small>{dateText(bundle.financial?.reportDate || "")}</small>
            </article>
            <article>
              <span>营收同比</span>
              <strong>{metric(bundle.financial?.revenueGrowth, "%")}</strong>
              <small>
                净利同比 {metric(bundle.financial?.profitGrowth, "%")}
              </small>
            </article>
            <article>
              <span>毛利率</span>
              <strong>{metric(bundle.financial?.grossMargin, "%")}</strong>
              <small>净利率 {metric(bundle.financial?.netMargin, "%")}</small>
            </article>
            <article>
              <span>资产负债率</span>
              <strong>{metric(bundle.financial?.debtRatio, "%")}</strong>
              <small>EPS {metric(bundle.financial?.eps)}</small>
            </article>
          </div>

          <div className="announcements">
            <div className="chart-heading">
              <h3>最近公告</h3>
              <span>免费 · 东方财富 · 最新 12 条</span>
            </div>
            {bundle.announcements.length ? (
              <ol>
                {bundle.announcements.map((announcement) => (
                  <li key={`${announcement.date}-${announcement.title}`}>
                    <time>{dateText(announcement.date)}</time>
                    <div>
                      <a
                        href={announcement.url}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {announcement.title}
                      </a>
                      <small>
                        {[announcement.category, announcement.source]
                          .filter(Boolean)
                          .join(" · ")}
                      </small>
                    </div>
                  </li>
                ))}
              </ol>
            ) : (
              <p className="detail-empty-copy">
                暂未查询到这个标的的近期公告。
              </p>
            )}
          </div>

          {bundle.warnings.length > 0 && (
            <div className="notice warning">
              <strong>部分数据未加载</strong>
              {bundle.warnings.map((warning) => (
                <span key={warning}>{warning}</span>
              ))}
            </div>
          )}
        </div>
      )}

      {!bundle && !error && (
        <div className="detail-loading" role="status">
          {loading ? "正在读取估值、财务指标与公开公告…" : "暂无研究数据。"}
        </div>
      )}
    </section>
  );
};
