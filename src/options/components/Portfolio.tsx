import React, { useEffect, useMemo, useState } from "react";
import { NavLink, matchPath, useLocation, useNavigate } from "react-router-dom";
import { useInvestmentStore } from "../../store";
import { useConfigStore } from "../../store/configStore";
import { FinanceServiceFactory } from "../../services/factory";
import { PriceUpdater } from "../../services/priceUpdater";
import { QuickEntry } from "./QuickEntry";
import { AnalyticsDashboard } from "./AnalyticsDashboard";
import { HoldingsTable } from "./HoldingsTable";
import { SecurityDetail } from "./SecurityDetail";
import { DataSourceConfig } from "./DataSourceConfig";
import { DataImportExport } from "./DataImportExport";
import { DecisionDashboard } from "./DecisionDashboard";
import { MarketList } from "./MarketList";

type View = "dashboard" | "market" | "overview" | "detail" | "settings";

const VIEW_PATHS: Record<Exclude<View, "detail">, string> = {
  dashboard: "/dashboard",
  market: "/market",
  overview: "/portfolio",
  settings: "/settings",
};

const viewFromPath = (pathname: string): View | null => {
  if (matchPath({ path: "/portfolio/:investmentId", end: true }, pathname)) {
    return "detail";
  }
  const entry = Object.entries(VIEW_PATHS).find(
    ([, path]) => path === pathname,
  );
  return (entry?.[0] as View | undefined) || null;
};

const money = (value: number) =>
  "¥" +
  value.toLocaleString("zh-CN", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });

export const Portfolio: React.FC = () => {
  const {
    investments,
    loadInvestments,
    persistenceState,
    persistenceMessage,
    retryBackendSync,
  } = useInvestmentStore();
  const { defaultSource, loadConfig, theme, setTheme } = useConfigStore();
  const location = useLocation();
  const routerNavigate = useNavigate();
  const matchedView = viewFromPath(location.pathname);
  const view = matchedView || "dashboard";
  const detailMatch = matchPath(
    { path: "/portfolio/:investmentId", end: true },
    location.pathname,
  );
  const selectedInvestmentId = detailMatch?.params.investmentId || "";
  const [refreshing, setRefreshing] = useState(false);
  const [refreshMessage, setRefreshMessage] = useState("等待首次刷新");
  const updater = PriceUpdater.getInstance();

  useEffect(() => {
    let active = true;
    const initialize = async () => {
      await loadConfig();
      await loadInvestments();
      FinanceServiceFactory.setDefaultSource(
        useConfigStore.getState().defaultSource,
      );
      if (!useInvestmentStore.getState().investments.length) {
        if (active) setRefreshMessage("录入持仓后自动获取行情");
        return;
      }
      const result = await updater.refreshNow(true);
      if (active) setRefreshMessage(result.updated + " 项已更新");
    };
    void initialize();

    const interval = window.setInterval(async () => {
      if (
        document.visibilityState !== "visible" ||
        !useInvestmentStore.getState().investments.length
      )
        return;
      const result = await updater.refreshNow(true);
      if (active) {
        setRefreshMessage(
          result.updated +
            " 项已更新 · " +
            new Date(result.timestamp).toLocaleTimeString("zh-CN", {
              hour: "2-digit",
              minute: "2-digit",
            }),
        );
      }
    }, 60_000);
    return () => {
      active = false;
      window.clearInterval(interval);
    };
  }, [loadInvestments, loadConfig, updater]);

  useEffect(() => {
    FinanceServiceFactory.setDefaultSource(defaultSource);
  }, [defaultSource]);

  useEffect(() => {
    if (!matchedView) {
      routerNavigate(VIEW_PATHS.dashboard, { replace: true });
    }
  }, [matchedView, routerNavigate]);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.style.colorScheme = theme;
  }, [theme]);

  const summary = useMemo(() => {
    let totalValue = 0;
    let dayChange = 0;
    let cost = 0;
    let costCoverage = 0;
    investments.forEach((investment) => {
      const price =
        investment.type === "cash" ? 1 : investment.currentPrice || 0;
      const value = price * investment.amount;
      totalValue += value;
      dayChange += (investment.priceChange || 0) * investment.amount;
      if (investment.averageCost != null) {
        cost += investment.averageCost * investment.amount;
        costCoverage += value;
      }
    });
    const driftCount = investments.filter((investment) => {
      if (!totalValue || !investment.targetPercentage) return false;
      const price =
        investment.type === "cash" ? 1 : investment.currentPrice || 0;
      const actual = ((price * investment.amount) / totalValue) * 100;
      return Math.abs(actual - investment.targetPercentage) >= 3;
    }).length;
    return { totalValue, dayChange, cost, costCoverage, driftCount };
  }, [investments]);

  const manualRefresh = async () => {
    setRefreshing(true);
    setRefreshMessage("正在连接行情源…");
    try {
      const result = await updater.refreshNow(true);
      setRefreshMessage(
        result.updated +
          " 项成功" +
          (result.failed ? "，" + result.failed + " 项失败" : "") +
          " · " +
          new Date(result.timestamp).toLocaleTimeString("zh-CN", {
            hour: "2-digit",
            minute: "2-digit",
          }),
      );
    } finally {
      setRefreshing(false);
    }
  };

  const activeNav = view === "detail" ? "overview" : view;
  const pageMeta =
    view === "dashboard"
      ? { kicker: "DECISION ROOM", title: "决策仪表盘" }
      : view === "market"
        ? { kicker: "MARKET RADAR", title: "市场股票池" }
        : view === "settings"
          ? { kicker: "SYSTEM CONTROL", title: "数据与预警设置" }
          : view === "detail"
            ? { kicker: "SECURITY DOSSIER", title: "标的详情" }
            : { kicker: "PRIVATE LEDGER", title: "组合总览" };

  const navigate = (next: View) => {
    const path = next === "detail" ? VIEW_PATHS.overview : VIEW_PATHS[next];
    routerNavigate(path);
    window.scrollTo({ top: 0, behavior: "smooth" });
  };

  const openQuickEntry = () => {
    routerNavigate(VIEW_PATHS.overview);
    window.setTimeout(
      () =>
        document.getElementById("quick-entry")?.scrollIntoView({
          behavior: "smooth",
          block: "start",
        }),
      0,
    );
  };

  useEffect(() => {
    document.title = `${pageMeta.title} · CNY Warden`;
  }, [pageMeta.title]);

  const ledger = (
    <section className="portfolio-ledger" aria-label="组合摘要">
      <div className="primary-balance">
        <span>组合总市值</span>
        <strong>{money(summary.totalValue)}</strong>
        <small>{investments.length} 项资产 · 本地账本</small>
      </div>
      <dl>
        <div>
          <dt>今日变动</dt>
          <dd className={summary.dayChange >= 0 ? "up" : "down"}>
            {summary.dayChange >= 0 ? "+" : ""}
            {money(summary.dayChange)}
          </dd>
        </div>
        <div>
          <dt>成本覆盖</dt>
          <dd>
            {summary.totalValue
              ? ((summary.costCoverage / summary.totalValue) * 100).toFixed(0) +
                "%"
              : "—"}
          </dd>
        </div>
        <div>
          <dt>已录入成本</dt>
          <dd>{summary.cost ? money(summary.cost) : "待补充"}</dd>
        </div>
        <div>
          <dt>偏离 ≥ 3%</dt>
          <dd>{summary.driftCount} 项</dd>
        </div>
      </dl>
    </section>
  );

  return (
    <main id="main-content" className="app-shell" tabIndex={-1}>
      <aside className="app-sidebar" aria-label="主导航">
        <div className="sidebar-brand">
          <span className="brand-mark" aria-hidden="true">
            ¥
          </span>
          <div>
            <strong>CNY WARDEN</strong>
            <small>人民币资产看板</small>
          </div>
        </div>

        <nav className="sidebar-nav">
          {(
            [
              ["dashboard", "01", "决策仪表盘", "估值与仓位"],
              ["market", "02", "市场列表", "沪深质地扫描"],
              ["overview", "03", "组合总览", "结构与持仓"],
              ["settings", "04", "数据设置", "数据源与预警"],
            ] as Array<[View, string, string, string]>
          ).map(([value, index, label, description]) => (
            <NavLink
              key={value}
              to={VIEW_PATHS[value as Exclude<View, "detail">]}
              aria-current={activeNav === value ? "page" : undefined}
              className={activeNav === value ? "is-active" : ""}
              onClick={() => window.scrollTo({ top: 0, behavior: "smooth" })}
            >
              <span>{index}</span>
              <div>
                <strong>{label}</strong>
                <small>{description}</small>
              </div>
            </NavLink>
          ))}
        </nav>

        <button
          type="button"
          className="sidebar-entry"
          onClick={openQuickEntry}
        >
          <span aria-hidden="true">＋</span>
          快速录入持仓
        </button>

        <div className="sidebar-utility">
          <button
            type="button"
            className="theme-toggle"
            aria-label={theme === "light" ? "切换至深色主题" : "切换至浅色主题"}
            onClick={() => setTheme(theme === "light" ? "dark" : "light")}
          >
            <span className="theme-toggle-icon" aria-hidden="true">
              {theme === "light" ? "☼" : "☾"}
            </span>
            <span>
              <strong>{theme === "light" ? "浅色主题" : "深色主题"}</strong>
              <small>点击切换外观</small>
            </span>
          </button>

          <div className="sidebar-runtime">
            <div>
              <span
                className={
                  "status-dot " +
                  (persistenceState === "backend" ? "" : "is-warning")
                }
                aria-hidden="true"
              />
              <strong>
                {persistenceState === "backend"
                  ? "后端主账本"
                  : persistenceState === "syncing"
                    ? "正在同步"
                    : "本地镜像"}
              </strong>
            </div>
            <small>{persistenceMessage}</small>
            {(persistenceState === "error" ||
              persistenceState === "offline") && (
              <button
                type="button"
                className="sidebar-sync-button"
                onClick={() => void retryBackendSync()}
              >
                重试同步
              </button>
            )}
            <span>
              {refreshMessage} · 行情 {defaultSource}
            </span>
          </div>
        </div>
      </aside>

      <section className="app-workspace">
        <header className="portfolio-header workspace-header">
          <div>
            <div className="section-kicker">{pageMeta.kicker}</div>
            <h1>{pageMeta.title}</h1>
          </div>
          <div className="market-status">
            <span className="status-dot" aria-hidden="true" />
            <div>
              <strong>行情自动刷新</strong>
              <small>{refreshMessage}</small>
            </div>
            <button
              type="button"
              className="refresh-button"
              onClick={manualRefresh}
              disabled={refreshing || !investments.length}
            >
              {refreshing ? "刷新中…" : "立即刷新"}
            </button>
          </div>
        </header>

        <div className="workspace-content">
          {view === "detail" && (
            <SecurityDetail
              investmentId={selectedInvestmentId}
              onBack={() => navigate("overview")}
              onOpenSettings={() => navigate("settings")}
            />
          )}

          {view === "dashboard" && (
            <>
              {ledger}
              <DecisionDashboard />
            </>
          )}

          {view === "market" && <MarketList />}

          {view === "overview" && (
            <>
              {ledger}
              <QuickEntry />
              <AnalyticsDashboard />
              <HoldingsTable
                onOpenDetail={(investmentId) => {
                  routerNavigate(
                    `/portfolio/${encodeURIComponent(investmentId)}`,
                  );
                  window.scrollTo({ top: 0, behavior: "smooth" });
                }}
              />
            </>
          )}

          {view === "settings" && (
            <div className="settings-view">
              <DataSourceConfig />
              <DataImportExport />
            </div>
          )}
        </div>

        <footer className="portfolio-footer">
          <span>数据仅供个人研究与资产记录，不构成投资建议。</span>
          <span>行情：{defaultSource} · 研究：本地按需加载</span>
        </footer>
      </section>
    </main>
  );
};
