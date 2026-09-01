import React, { useEffect, useMemo, useState } from "react";
import { useInvestmentStore } from "../../store";
import { useConfigStore } from "../../store/configStore";
import {
  BackendPortfolioAIItem,
  LocalBackendClient,
} from "../../services/localBackend";
import { SecurityType } from "../../services/types";

const TYPE_OPTIONS: Array<{ value: SecurityType; label: string }> = [
  { value: "stock", label: "股票" },
  { value: "etf", label: "ETF" },
  { value: "fund", label: "基金" },
  { value: "bond", label: "债券" },
  { value: "gold", label: "黄金" },
  { value: "cash", label: "现金" },
];

type Filter = "all" | "over" | "under" | "unpriced";
const money = (value: number) =>
  `¥${value.toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
const SOURCE_LABELS: Record<string, string> = {
  eastmoney_stock: "东方财富行情",
  eastmoney_fund: "天天基金净值",
  sina_stock: "新浪行情",
  local: "本地固定值",
  direct: "直连行情",
};

export const HoldingsTable: React.FC<{
  onOpenDetail: (investmentId: string) => void;
}> = ({ onOpenDetail }) => {
  const { investments, updateInvestment, updateMarketData, removeInvestment } =
    useInvestmentStore();
  const { backendEnabled, backendBaseUrl, backendApiKey } = useConfigStore();
  const [ratings, setRatings] = useState<
    Record<string, BackendPortfolioAIItem>
  >({});
  const [filter, setFilter] = useState<Filter>("all");
  const [query, setQuery] = useState("");

  useEffect(() => {
    let active = true;
    if (!backendEnabled || !backendBaseUrl.trim()) {
      setRatings({});
      return () => {
        active = false;
      };
    }
    new LocalBackendClient({
      baseUrl: backendBaseUrl,
      apiKey: backendApiKey,
    })
      .getLatestPortfolioAIAnalysis()
      .then((payload) => {
        if (!active) return;
        setRatings(
          Object.fromEntries(
            (payload.analysis?.items || []).map((item) => [
              item.investmentId,
              item,
            ]),
          ),
        );
      })
      .catch(() => {
        if (active) setRatings({});
      });
    return () => {
      active = false;
    };
  }, [backendApiKey, backendBaseUrl, backendEnabled, investments]);
  const total = investments.reduce(
    (sum, investment) =>
      sum +
      (investment.type === "cash" ? 1 : investment.currentPrice || 0) *
        investment.amount,
    0,
  );
  const rows = useMemo(
    () =>
      investments
        .map((investment) => {
          const price =
            investment.type === "cash" ? 1 : investment.currentPrice || 0;
          const value = price * investment.amount;
          const actual = total ? (value / total) * 100 : 0;
          const profit =
            investment.averageCost != null
              ? (price - investment.averageCost) * investment.amount
              : undefined;
          return {
            investment,
            price,
            value,
            actual,
            profit,
            drift: actual - investment.targetPercentage,
          };
        })
        .filter((row) => {
          const textMatch = `${row.investment.name}${row.investment.code}`
            .toLowerCase()
            .includes(query.toLowerCase());
          if (!textMatch) return false;
          if (filter === "over")
            return row.investment.targetPercentage > 0 && row.drift > 0;
          if (filter === "under")
            return row.investment.targetPercentage > 0 && row.drift < 0;
          if (filter === "unpriced")
            return (
              row.investment.type !== "cash" && !row.investment.currentPrice
            );
          return true;
        }),
    [investments, total, filter, query],
  );

  const normalizeTargets = () => {
    const totalTarget = investments.reduce(
      (sum, investment) => sum + investment.targetPercentage,
      0,
    );
    if (!totalTarget) return;
    updateMarketData(
      investments.map((investment) => ({
        id: investment.id,
        data: {
          targetPercentage: Number(
            ((investment.targetPercentage / totalTarget) * 100).toFixed(2),
          ),
        },
      })),
    );
  };

  return (
    <section className="holdings-section" aria-labelledby="holdings-title">
      <div className="holdings-toolbar">
        <div>
          <div className="section-kicker">LIVE HOLDINGS</div>
          <h2 id="holdings-title">持仓账本</h2>
        </div>
        <div className="holding-filters">
          <button
            type="button"
            className="text-button"
            onClick={normalizeTargets}
            disabled={
              !investments.some((investment) => investment.targetPercentage > 0)
            }
          >
            目标归一到 100%
          </button>
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            aria-label="筛选持仓"
            placeholder="筛选名称或代码"
          />
          <select
            value={filter}
            onChange={(event) => setFilter(event.target.value as Filter)}
            aria-label="按目标状态筛选"
          >
            <option value="all">全部持仓</option>
            <option value="over">高于目标</option>
            <option value="under">低于目标</option>
            <option value="unpriced">等待行情</option>
          </select>
        </div>
      </div>
      <div className="table-scroll">
        <table className="holdings-table">
          <thead>
            <tr>
              <th>标的</th>
              <th>类型</th>
              <th>板块 / 行业</th>
              <th>行情</th>
              <th>份额</th>
              <th>成本价</th>
              <th>市值</th>
              <th>目标 / 实际</th>
              <th>持仓盈亏</th>
              <th>质地 / 建议</th>
              <th>
                <span className="sr-only">操作</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map(({ investment, price, value, actual, profit, drift }) => (
              <tr key={investment.id}>
                <td data-label="标的">
                  <button
                    type="button"
                    className="holding-detail-link"
                    onClick={() => onOpenDetail(investment.id)}
                  >
                    {investment.name}
                  </button>
                  <small>
                    {investment.code} ·{" "}
                    {investment.industry || investment.sector || "未分类"}
                  </small>
                </td>
                <td data-label="类型">
                  <select
                    className="holding-type-select"
                    value={investment.type}
                    aria-label={`${investment.name}资产类型`}
                    onChange={(event) =>
                      updateInvestment(investment.id, {
                        type: event.target.value as SecurityType,
                      })
                    }
                  >
                    {TYPE_OPTIONS.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </td>
                <td data-label="板块 / 行业">
                  <input
                    className="holding-sector-input"
                    type="text"
                    value={investment.industry || ""}
                    placeholder="自动识别"
                    aria-label={`${investment.name}板块或行业`}
                    onChange={(event) =>
                      updateInvestment(investment.id, {
                        industry: event.target.value || undefined,
                      })
                    }
                  />
                  <small>{investment.sector || "待补充地域板块"}</small>
                </td>
                <td data-label="行情">
                  <strong
                    className={
                      (investment.priceChangePercent || 0) >= 0 ? "up" : "down"
                    }
                  >
                    {price ? money(price) : "待刷新"}
                  </strong>
                  <small>
                    {investment.priceChangePercent == null
                      ? "—"
                      : `${investment.priceChangePercent >= 0 ? "+" : ""}${investment.priceChangePercent.toFixed(2)}%`}
                  </small>
                  {(investment.priceKind === "nav" ||
                    investment.priceSource ||
                    investment.priceStale) && (
                    <small title={investment.priceStaleReason}>
                      {[
                        investment.priceKind === "nav" ? "单位净值" : null,
                        investment.priceSource
                          ? SOURCE_LABELS[investment.priceSource] ||
                            investment.priceSource
                          : null,
                        investment.priceStale ? "缓存" : null,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </small>
                  )}
                </td>
                <td data-label="份额">
                  <input
                    type="number"
                    min="0"
                    step="any"
                    value={investment.amount}
                    aria-label={`${investment.name}份额`}
                    onChange={(event) =>
                      updateInvestment(investment.id, {
                        amount: Number(event.target.value) || 0,
                      })
                    }
                  />
                </td>
                <td data-label="成本价">
                  <input
                    type="number"
                    min="0"
                    step="any"
                    value={investment.averageCost ?? ""}
                    placeholder="—"
                    aria-label={`${investment.name}成本价`}
                    onChange={(event) =>
                      updateInvestment(investment.id, {
                        averageCost: event.target.value
                          ? Number(event.target.value)
                          : undefined,
                      })
                    }
                  />
                </td>
                <td data-label="市值">
                  <strong>{money(value)}</strong>
                  <small>
                    {total ? `${((value / total) * 100).toFixed(2)}%` : "—"}
                  </small>
                </td>
                <td data-label="目标 / 实际">
                  <div className="target-cell">
                    <input
                      type="number"
                      min="0"
                      max="100"
                      step="0.1"
                      value={investment.targetPercentage}
                      aria-label={`${investment.name}目标占比`}
                      onChange={(event) =>
                        updateInvestment(investment.id, {
                          targetPercentage: Number(event.target.value) || 0,
                        })
                      }
                    />
                    <span>% / {actual.toFixed(1)}%</span>
                    <i className={drift >= 0 ? "over" : "under"}>
                      {drift >= 0 ? "+" : ""}
                      {drift.toFixed(1)}
                    </i>
                  </div>
                </td>
                <td data-label="持仓盈亏">
                  {profit == null ? (
                    <span className="muted">补充成本价</span>
                  ) : (
                    <strong className={profit >= 0 ? "up" : "down"}>
                      {profit >= 0 ? "+" : ""}
                      {money(profit)}
                    </strong>
                  )}
                </td>
                <td data-label="质地 / 建议">
                  {ratings[investment.id] ? (
                    <button
                      type="button"
                      className="holding-rating"
                      onClick={() => onOpenDetail(investment.id)}
                      title={ratings[investment.id].qualitySummary}
                    >
                      <span
                        className={`quality-grade grade-${ratings[investment.id].qualityRating.toLowerCase()}`}
                      >
                        {ratings[investment.id].qualityRating}
                      </span>
                      <span>
                        <strong>{ratings[investment.id].actionLabel}</strong>
                        <small>{ratings[investment.id].qualitySummary}</small>
                      </span>
                    </button>
                  ) : (
                    <span className="rating-pending">
                      <strong>待每日分析</strong>
                      <small>尚无当前持仓评级</small>
                    </span>
                  )}
                </td>
                <td className="holding-row-actions">
                  <button
                    type="button"
                    className="text-button"
                    onClick={() => onOpenDetail(investment.id)}
                  >
                    详情
                  </button>
                  <button
                    type="button"
                    className="delete-button"
                    aria-label={`删除 ${investment.name}`}
                    onClick={() => removeInvestment(investment.id)}
                  >
                    删除
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!rows.length && (
          <div className="table-empty">没有符合当前筛选条件的持仓。</div>
        )}
      </div>
    </section>
  );
};
