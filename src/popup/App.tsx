import React, { useEffect, useMemo, useState } from "react";
import { useInvestmentStore } from "../store";
import { useConfigStore } from "../store/configStore";
import { FinanceServiceFactory } from "../services/factory";
import { PriceUpdater } from "../services/priceUpdater";

const money = (value: number) =>
  `¥${value.toLocaleString("zh-CN", { maximumFractionDigits: 0 })}`;

export const App: React.FC = () => {
  const { investments, loadInvestments } = useInvestmentStore();
  const { loadConfig, theme } = useConfigStore();
  const [refreshing, setRefreshing] = useState(false);

  const refresh = async () => {
    setRefreshing(true);
    try {
      await PriceUpdater.getInstance().refreshNow(true);
    } finally {
      setRefreshing(false);
    }
  };

  useEffect(() => {
    const initialize = async () => {
      await loadConfig();
      await loadInvestments();
      FinanceServiceFactory.setDefaultSource(
        useConfigStore.getState().defaultSource,
      );
      if (useInvestmentStore.getState().investments.length) await refresh();
    };
    initialize();
  }, [loadInvestments, loadConfig]);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.style.colorScheme = theme;
  }, [theme]);

  const summary = useMemo(() => {
    const rows = investments
      .map((investment) => {
        const price =
          investment.type === "cash" ? 1 : investment.currentPrice || 0;
        return {
          ...investment,
          value: price * investment.amount,
          contribution: (investment.priceChange || 0) * investment.amount,
        };
      })
      .sort((a, b) => b.value - a.value);
    const total = rows.reduce((sum, row) => sum + row.value, 0);
    const dayChange = rows.reduce((sum, row) => sum + row.contribution, 0);
    return { rows, total, dayChange };
  }, [investments]);

  return (
    <main className="popup-shell">
      <header>
        <div>
          <p>CNY WARDEN</p>
          <h1>组合速览</h1>
        </div>
        <button
          type="button"
          className="popup-refresh"
          onClick={refresh}
          disabled={refreshing || !investments.length}
          aria-label="刷新行情"
        >
          {refreshing ? "刷新中" : "刷新"}
        </button>
      </header>
      <section className="popup-balance">
        <span>总市值</span>
        <strong>{money(summary.total)}</strong>
        <small className={summary.dayChange >= 0 ? "up" : "down"}>
          今日 {summary.dayChange >= 0 ? "+" : ""}
          {money(summary.dayChange)}
        </small>
      </section>
      {summary.rows.length ? (
        <ol className="popup-holdings">
          {summary.rows.slice(0, 6).map((row) => (
            <li key={row.id}>
              <div>
                <strong>{row.name}</strong>
                <small>{row.code}</small>
              </div>
              <div>
                <strong>{money(row.value)}</strong>
                <small>
                  {summary.total
                    ? `${((row.value / summary.total) * 100).toFixed(1)}%`
                    : "—"}
                </small>
              </div>
              <i>
                <span
                  style={{
                    width: `${summary.total ? Math.max((row.value / summary.total) * 100, 2) : 0}%`,
                  }}
                />
              </i>
            </li>
          ))}
        </ol>
      ) : (
        <div className="popup-empty">
          <strong>组合还是空的</strong>
          <span>打开管理页录入第一笔持仓，行情和分析会自动生成。</span>
        </div>
      )}
      <a href="options.html" target="_blank" className="popup-manage">
        打开完整资产看板 <span aria-hidden="true">→</span>
      </a>
    </main>
  );
};
