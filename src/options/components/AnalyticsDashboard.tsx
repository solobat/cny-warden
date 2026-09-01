import React, { useEffect, useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Legend,
  Pie,
  PieChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Investment, useInvestmentStore } from "../../store";
import { useConfigStore } from "../../store/configStore";
import {
  BackendPortfolioSnapshot,
  LocalBackendClient,
} from "../../services/localBackend";

const TYPE_LABELS: Record<string, string> = {
  stock: "股票",
  fund: "基金",
  etf: "ETF",
  bond: "债券",
  gold: "黄金",
  cash: "现金",
};
const COLORS = [
  "#a63d2f",
  "#2f6656",
  "#c38b2e",
  "#6c5d8c",
  "#4d6f93",
  "#8a6f4d",
];
const money = (value: number) =>
  `¥${value.toLocaleString("zh-CN", { maximumFractionDigits: 0 })}`;

const valueOf = (investment: Investment) =>
  (investment.type === "cash" ? 1 : investment.currentPrice || 0) *
  investment.amount;

export const AnalyticsDashboard: React.FC = () => {
  const { investments, snapshots } = useInvestmentStore();
  const { backendEnabled, backendBaseUrl, backendApiKey } = useConfigStore();
  const [backendHistory, setBackendHistory] = useState<
    BackendPortfolioSnapshot[]
  >([]);
  const [sectorDimension, setSectorDimension] = useState<"industry" | "region">(
    "industry",
  );

  useEffect(() => {
    let active = true;
    if (!backendEnabled || !backendBaseUrl.trim()) {
      setBackendHistory([]);
      return () => {
        active = false;
      };
    }
    new LocalBackendClient({
      baseUrl: backendBaseUrl,
      apiKey: backendApiKey,
    })
      .getPortfolioHistory(2000)
      .then((items) => {
        if (active) setBackendHistory(items);
      })
      .catch(() => {
        if (active) setBackendHistory([]);
      });
    return () => {
      active = false;
    };
  }, [backendApiKey, backendBaseUrl, backendEnabled, snapshots.length]);

  const analysis = useMemo(() => {
    const total = investments.reduce(
      (sum, investment) => sum + valueOf(investment),
      0,
    );
    const allocationMap = new Map<string, number>();
    const industryMap = new Map<string, number>();
    const regionMap = new Map<string, number>();
    let coveredCost = 0;
    let coveredValue = 0;
    let staleCount = 0;
    let unpricedCount = 0;
    const rows = investments.map((investment) => {
      const price =
        investment.type === "cash" ? 1 : investment.currentPrice || 0;
      const value = valueOf(investment);
      const actual = total ? (value / total) * 100 : 0;
      const drift = actual - investment.targetPercentage;
      const contribution = (investment.priceChange || 0) * investment.amount;
      if (investment.averageCost != null) {
        coveredCost += investment.averageCost * investment.amount;
        coveredValue += value;
      }
      if (investment.type !== "cash" && !investment.currentPrice)
        unpricedCount += 1;
      if (investment.priceStale) staleCount += 1;
      allocationMap.set(
        investment.type,
        (allocationMap.get(investment.type) || 0) + value,
      );
      industryMap.set(
        investment.industry ||
          investment.sector ||
          TYPE_LABELS[investment.type] ||
          "未分类",
        (industryMap.get(
          investment.industry ||
            investment.sector ||
            TYPE_LABELS[investment.type] ||
            "未分类",
        ) || 0) + value,
      );
      regionMap.set(
        investment.sector ||
          investment.industry ||
          TYPE_LABELS[investment.type] ||
          "未分类",
        (regionMap.get(
          investment.sector ||
            investment.industry ||
            TYPE_LABELS[investment.type] ||
            "未分类",
        ) || 0) + value,
      );
      return {
        id: investment.id,
        code: investment.code,
        name: investment.name,
        type: investment.type,
        typeLabel: TYPE_LABELS[investment.type] || investment.type,
        industry: investment.industry,
        sector: investment.sector,
        amount: investment.amount,
        price,
        value,
        actual,
        target: investment.targetPercentage,
        drift,
        contribution,
      };
    });
    return {
      total,
      coveredProfit: coveredValue - coveredCost,
      coveredProfitRate:
        coveredCost > 0
          ? ((coveredValue - coveredCost) / coveredCost) * 100
          : 0,
      costCoverage: total > 0 ? (coveredValue / total) * 100 : 0,
      hhi: rows.reduce((sum, row) => sum + row.actual * row.actual, 0),
      largest: [...rows].sort((a, b) => b.actual - a.actual)[0],
      staleCount,
      unpricedCount,
      allocation: Array.from(allocationMap, ([type, value]) => ({
        type,
        name: TYPE_LABELS[type] || type,
        value,
      })),
      holdings: [...rows].sort(
        (a, b) =>
          a.typeLabel.localeCompare(b.typeLabel, "zh-CN") || b.value - a.value,
      ),
      drift: rows
        .filter((row) => row.target > 0)
        .sort((a, b) => Math.abs(b.drift) - Math.abs(a.drift))
        .slice(0, 8),
      contribution: rows
        .filter((row) => row.contribution !== 0)
        .sort((a, b) => Math.abs(b.contribution) - Math.abs(a.contribution))
        .slice(0, 8),
      industries: Array.from(industryMap, ([name, value]) => ({
        name,
        value: total ? (value / total) * 100 : 0,
      }))
        .sort((a, b) => b.value - a.value)
        .slice(0, 8),
      regions: Array.from(regionMap, ([name, value]) => ({
        name,
        value: total ? (value / total) * 100 : 0,
      }))
        .sort((a, b) => b.value - a.value)
        .slice(0, 8),
    };
  }, [investments]);

  const history = useMemo(() => {
    const points = new Map<number, { timestamp: Date; value: number }>();
    backendHistory.forEach((snapshot) => {
      const timestamp = new Date(snapshot.capturedAt);
      points.set(timestamp.getTime(), {
        timestamp,
        value: snapshot.totalValue,
      });
    });
    snapshots.forEach((snapshot) => {
      const timestamp = new Date(snapshot.timestamp);
      points.set(timestamp.getTime(), {
        timestamp,
        value: snapshot.totalValue,
      });
    });
    return Array.from(points.values())
      .sort((a, b) => a.timestamp.getTime() - b.timestamp.getTime())
      .map((point) => ({
        time: point.timestamp.toLocaleString("zh-CN", {
          month: "numeric",
          day: "numeric",
          hour: "2-digit",
          minute: "2-digit",
        }),
        value: point.value,
      }));
  }, [backendHistory, snapshots]);
  const sectorData =
    sectorDimension === "industry" ? analysis.industries : analysis.regions;

  if (!investments.length) {
    return (
      <section className="empty-analysis">
        <span>01</span>
        <h2>从第一笔持仓开始看见组合结构</h2>
        <p>
          录入标的后，这里会自动生成资产分布、目标偏差、日内贡献和历史市值曲线。
        </p>
      </section>
    );
  }

  return (
    <section className="analysis-board" aria-labelledby="analysis-title">
      <div className="section-kicker">PORTFOLIO INTELLIGENCE</div>
      <h2 id="analysis-title">组合分析</h2>
      <div className="risk-summary" aria-label="组合风险摘要">
        <article>
          <span>成本覆盖收益</span>
          <strong className={analysis.coveredProfit >= 0 ? "up" : "down"}>
            {analysis.coveredProfit >= 0 ? "+" : ""}
            {money(analysis.coveredProfit)}
          </strong>
          <small>
            {analysis.coveredProfitRate >= 0 ? "+" : ""}
            {analysis.coveredProfitRate.toFixed(2)}% · 覆盖组合{" "}
            {analysis.costCoverage.toFixed(0)}%
          </small>
        </article>
        <article>
          <span>集中度 · HHI</span>
          <strong>{analysis.hhi.toFixed(0)}</strong>
          <small>
            {analysis.hhi >= 2500
              ? "集中度较高"
              : analysis.hhi >= 1500
                ? "集中度中等"
                : "分散度较高"}
          </small>
        </article>
        <article>
          <span>最大单一持仓</span>
          <strong>{analysis.largest?.actual.toFixed(1) || "0.0"}%</strong>
          <small>{analysis.largest?.name || "—"}</small>
        </article>
        <article>
          <span>数据质量</span>
          <strong>
            {analysis.unpricedCount + analysis.staleCount === 0
              ? "完整"
              : String(analysis.unpricedCount + analysis.staleCount) + " 项"}
          </strong>
          <small>
            {analysis.unpricedCount} 项待行情 · {analysis.staleCount} 项缓存
          </small>
        </article>
      </div>
      <div className="analysis-grid">
        <article className="chart-panel allocation-panel">
          <div className="chart-heading">
            <h3>资产分布</h3>
            <span>按实时市值</span>
          </div>
          <div
            className="chart-canvas"
            role="img"
            aria-label="按资产类型统计的组合市值分布环形图"
          >
            <ResponsiveContainer width="100%" height="100%">
              <PieChart>
                <Pie
                  data={analysis.allocation}
                  dataKey="value"
                  nameKey="name"
                  innerRadius="55%"
                  outerRadius="80%"
                  paddingAngle={2}
                >
                  {analysis.allocation.map((entry, index) => (
                    <Cell
                      key={entry.name}
                      fill={COLORS[index % COLORS.length]}
                    />
                  ))}
                </Pie>
                <Tooltip formatter={(value: number) => money(value)} />
                <Legend iconType="circle" />
              </PieChart>
            </ResponsiveContainer>
          </div>
        </article>

        <article className="chart-panel drift-panel">
          <div className="chart-heading">
            <h3>目标偏差</h3>
            <span>实际占比 − 目标占比</span>
          </div>
          <div
            className="chart-canvas"
            role="img"
            aria-label="实际占比相对目标占比偏差条形图"
          >
            {analysis.drift.length ? (
              <ResponsiveContainer width="100%" height="100%">
                <BarChart
                  data={analysis.drift}
                  layout="vertical"
                  margin={{ left: 4, right: 20 }}
                >
                  <CartesianGrid strokeDasharray="2 4" horizontal={false} />
                  <XAxis type="number" unit="%" tick={{ fontSize: 11 }} />
                  <YAxis
                    type="category"
                    dataKey="name"
                    width={72}
                    tick={{ fontSize: 11 }}
                  />
                  <ReferenceLine x={0} stroke="#81786c" />
                  <Tooltip
                    formatter={(value: number) => `${value.toFixed(2)}%`}
                  />
                  <Bar dataKey="drift" name="偏差" radius={[0, 3, 3, 0]}>
                    {analysis.drift.map((entry) => (
                      <Cell
                        key={entry.name}
                        fill={entry.drift >= 0 ? "#a63d2f" : "#2f6656"}
                      />
                    ))}
                  </Bar>
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <p className="chart-empty">设置目标占比后显示偏差。</p>
            )}
          </div>
        </article>

        <article className="chart-panel allocation-detail-panel">
          <details className="allocation-disclosure">
            <summary>
              <h3>资产分布明细</h3>
              <span>
                {investments.length} 项持仓 · 合计 {money(analysis.total)}
              </span>
            </summary>
            <div className="allocation-disclosure-body">
              <p className="allocation-note">
                类型来自录入时的数据源或代码规则；如分类不符，可在“持仓账本”的类型列直接修改。
              </p>
              <div className="allocation-table-scroll">
                <table className="allocation-table">
                  <thead>
                    <tr>
                      <th>系统分类</th>
                      <th>标的</th>
                      <th>板块 / 行业</th>
                      <th>份额 × 最新价</th>
                      <th>市值</th>
                      <th>组合占比</th>
                    </tr>
                  </thead>
                  <tbody>
                    {analysis.holdings.map((holding) => {
                      const colorIndex = analysis.allocation.findIndex(
                        (entry) => entry.type === holding.type,
                      );
                      return (
                        <tr key={holding.id}>
                          <td>
                            <span className="allocation-type">
                              <i
                                style={{
                                  backgroundColor:
                                    COLORS[
                                      Math.max(colorIndex, 0) % COLORS.length
                                    ],
                                }}
                              />
                              {holding.typeLabel}
                            </span>
                          </td>
                          <td>
                            <strong>{holding.name}</strong>
                            <small>{holding.code}</small>
                          </td>
                          <td>
                            <strong>{holding.industry || "未分类"}</strong>
                            <small>{holding.sector || "—"}</small>
                          </td>
                          <td>
                            {holding.amount.toLocaleString("zh-CN", {
                              maximumFractionDigits: 4,
                            })}{" "}
                            ×{" "}
                            {holding.price
                              ? `¥${holding.price.toLocaleString("zh-CN", {
                                  maximumFractionDigits: 4,
                                })}`
                              : "待行情"}
                          </td>
                          <td>{money(holding.value)}</td>
                          <td>{holding.actual.toFixed(2)}%</td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            </div>
          </details>
        </article>

        <article className="chart-panel history-panel">
          <div className="chart-heading">
            <h3>组合市值轨迹</h3>
            <span>
              {backendHistory.length
                ? "后端长期留存 · " + history.length + " 点"
                : "每 5 分钟留存快照"}
            </span>
          </div>
          <div
            className="chart-canvas"
            role="img"
            aria-label="组合总市值随时间变化的面积图"
          >
            {history.length > 1 ? (
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={history} margin={{ left: 4, right: 12 }}>
                  <defs>
                    <linearGradient id="valueFill" x1="0" y1="0" x2="0" y2="1">
                      <stop
                        offset="5%"
                        stopColor="#a63d2f"
                        stopOpacity={0.25}
                      />
                      <stop offset="95%" stopColor="#a63d2f" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="2 4" vertical={false} />
                  <XAxis
                    dataKey="time"
                    minTickGap={28}
                    tick={{ fontSize: 10 }}
                  />
                  <YAxis
                    tickFormatter={(value) => `${Math.round(value / 10000)}万`}
                    width={48}
                    tick={{ fontSize: 10 }}
                  />
                  <Tooltip formatter={(value: number) => money(value)} />
                  <Area
                    type="monotone"
                    dataKey="value"
                    name="总市值"
                    stroke="#a63d2f"
                    fill="url(#valueFill)"
                    strokeWidth={2}
                  />
                </AreaChart>
              </ResponsiveContainer>
            ) : (
              <p className="chart-empty">完成两次行情刷新后开始绘制趋势。</p>
            )}
          </div>
        </article>

        <article className="chart-panel contribution-panel">
          <div className="chart-heading">
            <h3>日内盈亏贡献</h3>
            <span>涨跌额 × 份额</span>
          </div>
          <div
            className="chart-canvas"
            role="img"
            aria-label="各持仓对当日组合涨跌贡献条形图"
          >
            {analysis.contribution.length ? (
              <ResponsiveContainer width="100%" height="100%">
                <BarChart
                  data={analysis.contribution}
                  margin={{ left: 4, right: 12 }}
                >
                  <CartesianGrid strokeDasharray="2 4" vertical={false} />
                  <XAxis
                    dataKey="name"
                    tick={{ fontSize: 10 }}
                    interval={0}
                    angle={-16}
                    height={52}
                  />
                  <YAxis
                    tickFormatter={(value) => `${Math.round(value)}`}
                    width={44}
                    tick={{ fontSize: 10 }}
                  />
                  <ReferenceLine y={0} stroke="#81786c" />
                  <Tooltip formatter={(value: number) => money(value)} />
                  <Bar
                    dataKey="contribution"
                    name="日内贡献"
                    radius={[3, 3, 0, 0]}
                  >
                    {analysis.contribution.map((entry) => (
                      <Cell
                        key={entry.name}
                        fill={entry.contribution >= 0 ? "#a63d2f" : "#2f6656"}
                      />
                    ))}
                  </Bar>
                </BarChart>
              </ResponsiveContainer>
            ) : (
              <p className="chart-empty">刷新交易日行情后显示贡献。</p>
            )}
          </div>
        </article>

        <article className="chart-panel sector-panel">
          <div className="chart-heading">
            <div>
              <h3>板块持仓占比</h3>
              <span>按实时市值 · 前八项</span>
            </div>
            <div className="chart-toggle" aria-label="板块统计维度">
              <button
                type="button"
                className={sectorDimension === "industry" ? "is-active" : ""}
                onClick={() => setSectorDimension("industry")}
              >
                行业板块
              </button>
              <button
                type="button"
                className={sectorDimension === "region" ? "is-active" : ""}
                onClick={() => setSectorDimension("region")}
              >
                地域板块
              </button>
            </div>
          </div>
          <div className="sector-chart-layout">
            <div
              className="sector-pie"
              role="img"
              aria-label="各行业板块持仓占比环形图"
            >
              <ResponsiveContainer width="100%" height="100%">
                <PieChart>
                  <Pie
                    data={sectorData}
                    dataKey="value"
                    nameKey="name"
                    innerRadius="52%"
                    outerRadius="82%"
                    paddingAngle={2}
                  >
                    {sectorData.map((sector, index) => (
                      <Cell
                        key={sector.name}
                        fill={COLORS[index % COLORS.length]}
                      />
                    ))}
                  </Pie>
                  <Tooltip
                    formatter={(value: number) => `${value.toFixed(2)}%`}
                  />
                </PieChart>
              </ResponsiveContainer>
            </div>
            <div className="sector-list">
              {sectorData.map((sector, index) => (
                <div className="sector-row" key={sector.name}>
                  <span>{sector.name}</span>
                  <div>
                    <i
                      style={{
                        width: `${Math.max(sector.value, 2)}%`,
                        backgroundColor: COLORS[index % COLORS.length],
                      }}
                    />
                  </div>
                  <strong>{sector.value.toFixed(1)}%</strong>
                </div>
              ))}
            </div>
          </div>
        </article>
      </div>
    </section>
  );
};
