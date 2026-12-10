import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  CartesianGrid,
  Cell,
  ReferenceLine,
  ResponsiveContainer,
  Scatter,
  ScatterChart,
  Tooltip,
  XAxis,
  YAxis,
  ZAxis,
} from "recharts";
import { useInvestmentStore } from "../../store";
import { useConfigStore } from "../../store/configStore";
import {
  BackendPortfolioAIAnalysis,
  BackendPortfolioAIItem,
  BackendPortfolioAdvice,
  BackendPortfolioAdviceItem,
  LocalBackendClient,
} from "../../services/localBackend";

const money = (value: number) =>
  "¥" +
  value.toLocaleString("zh-CN", {
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  });

const zoneLabel = {
  low: "历史低估区",
  fair: "合理区间",
  high: "历史高估区",
  unknown: "样本不足",
} as const;

const confidenceLabel = {
  high: "高置信",
  medium: "中等置信",
  low: "低置信",
} as const;

const fundamentalLabel = {
  supported: "质地已验证",
  unverified: "质地待验证",
  broken: "逻辑已破坏",
  not_applicable: "策略待验证",
} as const;

const adjustmentText = (item: BackendPortfolioAdviceItem) => {
  if (item.targetGapValue == null) return "数据或目标待核验，不计算差额";
  if (!item.targetGapValue) return "已达目标比例";
  return `${item.targetGapValue > 0 ? "低于目标" : "超出目标"} ${money(Math.abs(item.targetGapValue))} · 非交易金额`;
};

const aiAdjustmentText = (item: BackendPortfolioAIItem) => {
  if (item.researchBudget && item.researchBudget > 0)
    return `本轮研究额度 ≤ ${money(item.researchBudget)} · 下单前核验`;
  return "本轮新增额度为零";
};

const aiRiskLabel = {
  low: "组合风险较低",
  medium: "组合风险中等",
  high: "组合风险偏高",
} as const;

const thesisLabel = {
  supported: "逻辑有证据",
  uncertain: "逻辑待核验",
  broken: "逻辑疑似破坏",
  not_applicable: "不适用",
} as const;

const evidenceProgressText = (item: BackendPortfolioAIItem) => {
  if (!item.dimensions.length) {
    return item.missingEvidence[0] || item.reviewTrigger || "按低频周期复核";
  }
  const shortLabel = {
    competitive_position: "竞争",
    growth_engine: "增长",
    shareholder_quality: "股东",
  } as const;
  const parts = item.dimensions.map((dimension) => {
    if (dimension.status === "supported")
      return `${shortLabel[dimension.key]} 已验`;
    if (dimension.status === "broken")
      return `${shortLabel[dimension.key]} 破坏`;
    const sources = new Set(
      dimension.evidence.map((evidence) => evidence.sourceId).filter(Boolean),
    ).size;
    return `${shortLabel[dimension.key]} ${Math.min(sources, 2)}/2`;
  });
  return `证据进度：${parts.join(" · ")}`;
};

export const DecisionDashboard: React.FC = () => {
  const { investments } = useInvestmentStore();
  const { backendEnabled, backendBaseUrl, backendApiKey } = useConfigStore();
  const [advice, setAdvice] = useState<BackendPortfolioAdvice | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [aiAnalysis, setAIAnalysis] =
    useState<BackendPortfolioAIAnalysis | null>(null);
  const [aiConfigured, setAIConfigured] = useState<boolean | null>(null);
  const [aiLoading, setAILoading] = useState(false);
  const [aiError, setAIError] = useState("");
  const [aiNextRun, setAINextRun] = useState("");

  const loadAdvice = useCallback(
    async (force = false) => {
      if (!backendEnabled || !backendBaseUrl.trim()) {
        setAdvice(null);
        setError("启用本机数据服务后才能生成组合操作建议。");
        return;
      }
      setLoading(true);
      setError("");
      try {
        const next = await new LocalBackendClient({
          baseUrl: backendBaseUrl,
          apiKey: backendApiKey,
          timeoutMs: 30_000,
        }).getPortfolioAdvice(force);
        setAdvice(next);
      } catch (reason) {
        setError(
          reason instanceof Error ? reason.message : "组合建议暂不可用。",
        );
      } finally {
        setLoading(false);
      }
    },
    [backendApiKey, backendBaseUrl, backendEnabled],
  );

  useEffect(() => {
    void loadAdvice();
  }, [loadAdvice, investments]);

  const loadLatestAIAnalysis = useCallback(async () => {
    if (!backendEnabled || !backendBaseUrl.trim()) {
      setAIAnalysis(null);
      setAIConfigured(null);
      return;
    }
    try {
      const backend = new LocalBackendClient({
        baseUrl: backendBaseUrl,
        apiKey: backendApiKey,
        timeoutMs: 30_000,
      });
      const [payload, health] = await Promise.all([
        backend.getLatestPortfolioAIAnalysis(),
        backend.health(),
      ]);
      setAIConfigured(payload.configured);
      setAIAnalysis(payload.analysis || null);
      setAINextRun(health.aiNextRun || "");
      setAIError("");
    } catch (reason) {
      setAIError(
        reason instanceof Error ? reason.message : "AI 复核缓存暂不可用。",
      );
    }
  }, [backendApiKey, backendBaseUrl, backendEnabled]);

  useEffect(() => {
    void loadLatestAIAnalysis();
  }, [loadLatestAIAnalysis, investments]);

  useEffect(() => {
    const refreshVisibleData = () => {
      if (document.visibilityState !== "hidden") {
        void loadAdvice();
        void loadLatestAIAnalysis();
      }
    };
    window.addEventListener("focus", refreshVisibleData);
    document.addEventListener("visibilitychange", refreshVisibleData);
    const timer = window.setInterval(refreshVisibleData, 5 * 60_000);
    return () => {
      window.removeEventListener("focus", refreshVisibleData);
      document.removeEventListener("visibilitychange", refreshVisibleData);
      window.clearInterval(timer);
    };
  }, [loadAdvice, loadLatestAIAnalysis]);

  const runAIAnalysis = useCallback(async () => {
    if (!backendEnabled || !backendBaseUrl.trim()) return;
    setAILoading(true);
    setAIError("");
    try {
      const result = await new LocalBackendClient({
        baseUrl: backendBaseUrl,
        apiKey: backendApiKey,
        timeoutMs: 40 * 60_000,
      }).runPortfolioAIAnalysis(true);
      setAIAnalysis(result);
      setAIConfigured(true);
    } catch (reason) {
      setAIError(
        reason instanceof Error ? reason.message : "DeepSeek 复核失败。",
      );
    } finally {
      setAILoading(false);
    }
  }, [backendApiKey, backendBaseUrl, backendEnabled]);

  const view = useMemo(() => {
    const items = advice?.items || [];
    const operations = items
      .filter((item) => item.action !== "hold")
      .slice(0, 6);
    const scatter = items
      .filter(
        (item) =>
          item.weightsReliable &&
          item.valuation?.score != null &&
          item.targetWeight > 0,
      )
      .map((item) => ({
        name: item.name,
        code: item.code,
        valuation: item.valuation!.score!,
        drift: item.weightDrift,
        weight: Math.max(item.actualWeight, 1),
        action: item.actionLabel,
      }));
    return { items, operations, scatter };
  }, [advice]);

  return (
    <section className="decision-dashboard" aria-labelledby="decision-title">
      <header className="decision-heading">
        <div>
          <div className="section-kicker">SHENGJING COMBINATION METHOD</div>
          <h2 id="decision-title">组合方法操作建议</h2>
          <p>
            组合优先、低频再平衡；只有股票通过质地、估值、仓位与共享现金检查，才分配研究额度。
          </p>
        </div>
        <button
          type="button"
          className="secondary-action"
          onClick={() => void loadAdvice(true)}
          disabled={loading}
        >
          {loading ? "重新分析中…" : "刷新并重新分析"}
        </button>
      </header>

      {advice && (
        <div className="decision-summary">
          <article>
            <span>待复核补仓</span>
            <strong>{advice.summary.researchCount}</strong>
            <small>研究候选，需逐项通过加仓条件</small>
          </article>
          <article>
            <span>建议减仓</span>
            <strong>{advice.summary.reduceCount}</strong>
            <small>高估超配或集中度过高</small>
          </article>
          <article>
            <span>集中行业</span>
            <strong>{advice.summary.concentratedIndustryCount}</strong>
            <small>行业权重超过 20%</small>
          </article>
          <article>
            <span>
              {advice.summary.pricesReady ? "组合市值" : "已记录市值（待核验）"}
            </span>
            <strong className="decision-total">
              {money(advice.summary.totalValue)}
            </strong>
            <small>
              估值覆盖 {advice.summary.valuationCoverage.toFixed(0)}% · 账本版本{" "}
              {advice.portfolioRevision}
            </small>
          </article>
        </div>
      )}

      {advice?.summary.availableCash != null && (
        <div className="notice">
          仅新增股票 · 账本现金 {money(advice.summary.cashBalance ?? 0)} ·
          保留现金 {money(advice.summary.cashReserve ?? 0)} · 本轮共享现金上限{" "}
          {money(advice.summary.availableCash)}（含费用缓冲）。
          账户外资金需入账后才参与计算；研究额度不是下单金额。
        </div>
      )}

      {error && <div className="notice warning">{error}</div>}
      {advice?.warnings.map((warning) => (
        <div className="notice warning" key={warning}>
          {warning}
        </div>
      ))}

      {advice && view.operations.length > 0 && (
        <div className="action-ledger" aria-label="操作优先级清单">
          <div className="action-ledger-intro">
            <span>按优先级排列</span>
            <strong>{view.operations.length} 项需要关注</strong>
            <small>
              金额按当前组合总市值静态测算；优先用新增资金补低配项，再考虑卖出。
            </small>
          </div>
          <ol>
            {view.operations.map((item, index) => (
              <li key={item.investmentId} className={`action-${item.action}`}>
                <span className="action-rank">
                  {String(index + 1).padStart(2, "0")}
                </span>
                <div className="action-identity">
                  <strong>{item.name}</strong>
                  <small>
                    {item.code} · 实际{" "}
                    {item.weightsReliable
                      ? item.actualWeight.toFixed(1) + "%"
                      : "待核验"}{" "}
                    / 目标{" "}
                    {item.targetWeight
                      ? item.targetWeight.toFixed(1) + "%"
                      : "未设"}
                  </small>
                </div>
                <div className="action-command">
                  <strong>{item.actionLabel}</strong>
                  <small>{adjustmentText(item)}</small>
                </div>
                <p>{item.rationale[item.rationale.length - 1]}</p>
              </li>
            ))}
          </ol>
        </div>
      )}

      {advice && (
        <article className="ai-review" aria-labelledby="ai-review-title">
          <header className="ai-review-heading">
            <div>
              <div className="section-kicker">DEEPSEEK EVIDENCE REVIEW</div>
              <h3 id="ai-review-title">AI 基本面复核</h3>
              <p>
                DeepSeek
                按盛京组合方法复核财务指标、公告线索和证据缺口；仓位与金额仍由本机规则引擎计算。
                {aiNextRun
                  ? ` 后端每日自动运行，下次 ${new Date(aiNextRun).toLocaleString("zh-CN")}。`
                  : ""}
              </p>
            </div>
            <button
              type="button"
              className="secondary-action"
              onClick={() => void runAIAnalysis()}
              disabled={aiLoading || aiConfigured === false}
            >
              {aiLoading
                ? "DeepSeek 分析中…"
                : aiAnalysis
                  ? "重新进行 AI 复核"
                  : "运行 AI 复核"}
            </button>
          </header>

          {aiConfigured === false && (
            <div className="notice warning">
              后端尚未配置 DeepSeek API Key，请在 server/.env 中设置后重启服务。
            </div>
          )}
          {aiError && <div className="notice warning">{aiError}</div>}

          {aiAnalysis ? (
            <div className="ai-review-body">
              <div className={`ai-review-summary risk-${aiAnalysis.riskLevel}`}>
                <div>
                  <span>{aiRiskLabel[aiAnalysis.riskLevel]}</span>
                  <strong>{aiAnalysis.summary}</strong>
                </div>
                <small>
                  {aiAnalysis.model} · {confidenceLabel[aiAnalysis.confidence]}{" "}
                  · {new Date(aiAnalysis.generatedAt).toLocaleString("zh-CN")}
                  {aiAnalysis.cached ? " · 本地缓存" : ""}
                  {aiAnalysis.stale ? " · 已过期" : ""}
                  {aiAnalysis.decisionAsOf
                    ? ` · 仓位重算 ${new Date(aiAnalysis.decisionAsOf).toLocaleString("zh-CN")}`
                    : ""}
                  {aiAnalysis.usage?.totalTokens
                    ? ` · ${aiAnalysis.usage.totalTokens.toLocaleString("zh-CN")} tokens`
                    : ""}
                </small>
              </div>

              {aiAnalysis.items.length > 0 && (
                <ol className="ai-review-items">
                  {aiAnalysis.items.slice(0, 8).map((item, index) => (
                    <li key={item.investmentId}>
                      <span className="action-rank">
                        AI {String(index + 1).padStart(2, "0")}
                      </span>
                      <div className="ai-review-name">
                        <strong>{item.name}</strong>
                        <small>
                          {item.code} · {item.industry || "未分类"}{" "}
                          {item.weightsReliable
                            ? item.industryWeight.toFixed(1) + "%"
                            : "占比待核验"}
                        </small>
                      </div>
                      <div>
                        <div className="ai-rating-command">
                          <span
                            className={`quality-grade grade-${item.qualityRating.toLowerCase()}`}
                          >
                            {item.qualityRating}
                          </span>
                          <span
                            className={`decision-signal action-${item.action}`}
                          >
                            {item.actionLabel}
                          </span>
                        </div>
                        <small className="ai-thesis">
                          {thesisLabel[item.thesisStatus]} ·{" "}
                          {aiAdjustmentText(item)}
                        </small>
                      </div>
                      <div className="ai-review-reason">
                        <p>
                          {item.decisionReasons?.[0] ||
                            item.rationale[0] ||
                            "等待更多可核验信息。"}
                        </p>
                        {!!item.decisionReasons?.length && (
                          <details>
                            <summary>查看额度条件</summary>
                            <ul>
                              {item.decisionReasons.map((reason, index) => (
                                <li key={index}>{reason}</li>
                              ))}
                            </ul>
                          </details>
                        )}
                        <small title={item.missingEvidence.join("；")}>
                          {evidenceProgressText(item)}
                        </small>
                      </div>
                    </li>
                  ))}
                </ol>
              )}

              <details className="ai-review-evidence">
                <summary>查看组合观察、限制与数据边界</summary>
                <div>
                  <ul>
                    {aiAnalysis.portfolioObservations.map((item) => (
                      <li key={item}>{item}</li>
                    ))}
                  </ul>
                  <ul>
                    {aiAnalysis.limitations.map((item) => (
                      <li key={item}>{item}</li>
                    ))}
                  </ul>
                  <p>{aiAnalysis.disclaimer}</p>
                </div>
              </details>
            </div>
          ) : aiConfigured !== false ? (
            <p className="ai-review-empty">
              尚无当前账本版本的 AI
              复核。可以立即运行，也可以等待后端按每日计划自动生成。
            </p>
          ) : null}
        </article>
      )}

      {advice && (
        <div className="decision-grid">
          <article className="decision-map">
            <div className="chart-heading">
              <h3>估值—仓位矩阵</h3>
              <span>气泡大小代表组合权重</span>
            </div>
            <div className="decision-scatter">
              {view.scatter.length ? (
                <ResponsiveContainer width="100%" height="100%">
                  <ScatterChart
                    margin={{ top: 20, right: 24, bottom: 16, left: 8 }}
                  >
                    <CartesianGrid strokeDasharray="2 4" />
                    <XAxis
                      type="number"
                      dataKey="valuation"
                      name="估值分位"
                      domain={[0, 100]}
                      unit="%"
                      tick={{ fontSize: 10 }}
                    />
                    <YAxis
                      type="number"
                      dataKey="drift"
                      name="持仓偏离"
                      unit="%"
                      tick={{ fontSize: 10 }}
                    />
                    <ZAxis type="number" dataKey="weight" range={[80, 900]} />
                    <ReferenceLine
                      x={30}
                      stroke="#2f6656"
                      strokeDasharray="4 3"
                    />
                    <ReferenceLine
                      x={70}
                      stroke="#a63d2f"
                      strokeDasharray="4 3"
                    />
                    <ReferenceLine y={0} stroke="#81786c" />
                    <Tooltip
                      cursor={{ strokeDasharray: "3 3" }}
                      content={({ active, payload }) => {
                        const item = payload?.[0]?.payload;
                        if (!active || !item) return null;
                        return (
                          <div className="decision-tooltip">
                            <strong>{item.name}</strong>
                            <span>估值分位 {item.valuation.toFixed(1)}%</span>
                            <span>
                              仓位偏离 {item.drift >= 0 ? "+" : ""}
                              {item.drift.toFixed(1)}%
                            </span>
                            <small>{item.action}</small>
                          </div>
                        );
                      }}
                    />
                    <Scatter data={view.scatter}>
                      {view.scatter.map((item) => (
                        <Cell
                          key={item.code}
                          fill={
                            item.valuation >= 70 && item.drift > 0
                              ? "#a63d2f"
                              : item.valuation <= 30 && item.drift < 0
                                ? "#2f6656"
                                : "#b17b24"
                          }
                        />
                      ))}
                    </Scatter>
                  </ScatterChart>
                </ResponsiveContainer>
              ) : (
                <p className="chart-empty">取得股票估值后显示矩阵。</p>
              )}
            </div>
          </article>

          <article className="decision-priorities">
            <div className="chart-heading">
              <h3>完整分析明细</h3>
              <span>{view.items.length} 项资产</span>
            </div>
            <div className="decision-table-scroll">
              <table className="decision-table">
                <thead>
                  <tr>
                    <th>标的</th>
                    <th>操作</th>
                    <th>估值 / 质地</th>
                    <th>实际 / 目标</th>
                    <th>偏离 / 容忍带</th>
                    <th>目标差额（非交易金额）</th>
                    <th>置信度</th>
                  </tr>
                </thead>
                <tbody>
                  {view.items.map((item) => (
                    <tr key={item.investmentId}>
                      <td>
                        <strong>{item.name}</strong>
                        <small>{item.code}</small>
                      </td>
                      <td>
                        <span
                          className={`decision-signal action-${item.action}`}
                        >
                          {item.actionLabel}
                        </span>
                        <small>
                          {item.urgency === "high" ? "优先处理" : ""}
                        </small>
                      </td>
                      <td>
                        <strong
                          className={`valuation-zone ${item.valuation?.zone || "unknown"}`}
                        >
                          {item.valuation
                            ? zoneLabel[item.valuation.zone]
                            : item.assetType === "stock"
                              ? "暂无估值"
                              : "暂不适用"}
                        </strong>
                        <small>
                          {item.valuation?.score == null
                            ? "—"
                            : `综合 ${item.valuation.score.toFixed(1)}%`}
                        </small>
                        <small>
                          {fundamentalLabel[item.fundamentalStatus]}
                        </small>
                      </td>
                      <td>
                        <strong>
                          {item.weightsReliable
                            ? item.actualWeight.toFixed(1) + "%"
                            : "待核验"}{" "}
                          /{" "}
                          {item.targetWeight
                            ? item.targetWeight.toFixed(1) + "%"
                            : "未设"}
                        </strong>
                        <small>
                          {money(item.marketValue)} ·{" "}
                          {item.industry || "未分类"}{" "}
                          {item.weightsReliable
                            ? item.industryWeight.toFixed(1) + "%"
                            : "占比待核验"}
                        </small>
                      </td>
                      <td>
                        <strong
                          className={item.weightDrift >= 0 ? "up" : "down"}
                        >
                          {item.weightsReliable
                            ? `${item.weightDrift >= 0 ? "+" : ""}${item.weightDrift.toFixed(1)}%`
                            : "待核验"}
                        </strong>
                        <small>±{item.tolerance.toFixed(1)}%</small>
                      </td>
                      <td>
                        <strong>{adjustmentText(item)}</strong>
                        {!!item.buyBlockedReasons?.length && (
                          <small title={item.buyBlockedReasons.join("；")}>
                            {item.buyBlockedReasons[0]}
                          </small>
                        )}
                      </td>
                      <td>
                        <strong>{confidenceLabel[item.confidence]}</strong>
                        <small>
                          {item.evidenceGaps.length
                            ? `缺 ${item.evidenceGaps.length} 类证据`
                            : `依据 ${item.rationale.length} 条`}
                        </small>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </article>
        </div>
      )}

      {advice && (
        <details className="decision-methodology">
          <summary>查看分析规则与限制</summary>
          <div>
            <p>
              该页面使用 {advice.methodology.skillName}。低估为综合分位 ≤{" "}
              {advice.methodology.lowValuationCutoff}%，高估为 ≥{" "}
              {advice.methodology.highValuationCutoff}
              %。仓位容忍带按目标仓位的{" "}
              {(advice.methodology.targetToleranceRatio * 100).toFixed(0)}%
              计算，并限制在 {advice.methodology.minimumTolerance}–
              {advice.methodology.maximumTolerance} 个百分点。
            </p>
            <p>
              默认半年到一年做一次再平衡；硬集中风险与投资逻辑破坏例外。
              历史分位不等于内在价值。新增股票上限{" "}
              {advice.methodology.singleStockAddLimit ?? "待更新"}%、
              单股风险上限 {advice.methodology.singleStockHardLimit ?? "待更新"}
              %、 行业上限 {advice.methodology.industryHardLimit}
              %，均为本项目的策略参数。
              研究额度共用现金预算，不生成可执行股数；下单前仍需核验冻结资金、税费、整手和成交条件。
            </p>
          </div>
        </details>
      )}
    </section>
  );
};
