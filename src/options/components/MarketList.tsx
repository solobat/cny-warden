import React, { useCallback, useEffect, useMemo, useState } from "react";
import { useConfigStore } from "../../store/configStore";
import {
  BackendMarketPage,
  BackendMarketScanStatus,
  BackendMarketStock,
  LocalBackendClient,
  MarketGrade,
} from "../../services/localBackend";

const gradeLabel: Record<MarketGrade, string> = {
  A: "A 深度验证",
  B: "B 研究候选",
  C: "C 继续观察",
  D: "D 风险偏高",
  N: "N 待扫描",
};

const statusLabel = {
  supported: "证据支持",
  uncertain: "待完整核验",
  broken: "逻辑疑似破坏",
  positive: "财务质量向好",
  neutral: "财务质量平稳",
  negative: "财务质量走弱",
  favorable: "宏观顺风",
  adverse: "宏观逆风",
  low: "相对偏低",
  fair: "大致合理",
  high: "相对偏高",
  unknown: "估值待核验",
} as const;

const eventStatusLabel = {
  positive: "近期偏正面",
  neutral: "暂无方向性影响",
  negative: "近期偏负面",
  uncertain: "事件待核验",
} as const;

const shengjingStageLabel = {
  research_candidate: "研究候选",
  evidence_review: "继续核验",
  risk_review: "风险复核",
  broken: "逻辑疑似破坏",
  insufficient: "数据不足",
} as const;

type StateCapitalFilter = "" | "central" | "local" | "state" | "non_state";

const number = (value?: number, digits = 2) =>
  value == null || !Number.isFinite(value)
    ? "—"
    : value.toLocaleString("zh-CN", {
        minimumFractionDigits: digits,
        maximumFractionDigits: digits,
      });

const yi = (value?: number) =>
  value == null ? "—" : `${number(value / 100_000_000, 1)} 亿`;

const dateTime = (value?: string) => {
  const date = value ? new Date(value) : null;
  return date && Number.isFinite(date.getTime()) && date.getFullYear() >= 2000
    ? date.toLocaleString("zh-CN", {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
      })
    : "尚未运行";
};

export const MarketList: React.FC = () => {
  const { backendEnabled, backendBaseUrl, backendApiKey } = useConfigStore();
  const [data, setData] = useState<BackendMarketPage | null>(null);
  const [scan, setScan] = useState<BackendMarketScanStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [startingScan, setStartingScan] = useState(false);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [market, setMarket] = useState("");
  const [industry, setIndustry] = useState("");
  const [grade, setGrade] = useState("");
  const [stateCapital, setStateCapital] = useState<StateCapitalFilter>("");
  const [sort, setSort] = useState<
    "marketValue" | "rating" | "pe" | "pb" | "change" | "dividend"
  >("marketValue");
  const [direction, setDirection] = useState<"asc" | "desc">("desc");
  const [page, setPage] = useState(1);
  const [expanded, setExpanded] = useState("");

  const client = useMemo(
    () =>
      new LocalBackendClient({
        baseUrl: backendBaseUrl,
        apiKey: backendApiKey,
        timeoutMs: 90_000,
      }),
    [backendApiKey, backendBaseUrl],
  );

  const load = useCallback(async () => {
    if (!backendEnabled || !backendBaseUrl.trim()) {
      setError("启用本机数据服务后才能加载市场股票池。");
      return;
    }
    setLoading(true);
    setError("");
    try {
      const next = await client.getMarketStocks({
        q: query,
        market,
        industry,
        grade,
        stateCapital: stateCapital || undefined,
        sort,
        direction,
        page,
        pageSize: 50,
      });
      setData(next);
      setScan(next.scan);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "市场列表暂不可用。");
    } finally {
      setLoading(false);
    }
  }, [
    backendBaseUrl,
    backendEnabled,
    client,
    direction,
    grade,
    industry,
    market,
    page,
    query,
    sort,
    stateCapital,
  ]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 220);
    return () => window.clearTimeout(timer);
  }, [load]);

  useEffect(() => {
    const refreshVisibleData = () => {
      if (document.visibilityState !== "hidden") void load();
    };
    window.addEventListener("focus", refreshVisibleData);
    document.addEventListener("visibilitychange", refreshVisibleData);
    const timer = window.setInterval(refreshVisibleData, 10 * 60_000);
    return () => {
      window.removeEventListener("focus", refreshVisibleData);
      document.removeEventListener("visibilitychange", refreshVisibleData);
      window.clearInterval(timer);
    };
  }, [load]);

  useEffect(() => {
    if (!scan?.running) return;
    const timer = window.setInterval(async () => {
      try {
        const next = await client.getMarketScanStatus();
        setScan(next);
        if (!next.running) void load();
      } catch {
        // The main request surface already shows backend errors.
      }
    }, 5_000);
    return () => window.clearInterval(timer);
  }, [client, load, scan?.running]);

  const refreshUniverse = async () => {
    setRefreshing(true);
    setError("");
    try {
      await client.refreshMarket();
      await load();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "刷新股票池失败。");
    } finally {
      setRefreshing(false);
    }
  };

  const startScan = async () => {
    setStartingScan(true);
    setError("");
    try {
      setScan(await client.runMarketScan(false));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "启动扫描失败。");
    } finally {
      setStartingScan(false);
    }
  };

  const totalPages = Math.max(1, Math.ceil((data?.total || 0) / 50));
  const progress = scan?.total
    ? Math.min(100, (scan.processed / scan.total) * 100)
    : 0;

  return (
    <section
      className="market-directory"
      aria-labelledby="market-directory-title"
    >
      <header className="market-directory-heading">
        <div>
          <div className="section-kicker">A-SHARE QUALITY RADAR</div>
          <h2 id="market-directory-title">沪深质地雷达</h2>
          <p>
            沪深 A 股与创业板、科创板；总市值不足 100 亿元及 ST
            标的已在后端剔除。
          </p>
        </div>
        <div className="market-directory-actions">
          <button
            type="button"
            className="secondary-action"
            onClick={() => void refreshUniverse()}
            disabled={refreshing}
          >
            {refreshing ? "同步中…" : "同步行情"}
          </button>
          <button
            type="button"
            className="primary-action"
            onClick={() => void startScan()}
            disabled={startingScan || scan?.running}
          >
            {scan?.running
              ? "扫描进行中"
              : startingScan
                ? "启动中…"
                : "开始双方法扫描"}
          </button>
        </div>
      </header>

      {error && <div className="market-directory-error">{error}</div>}

      <div className="market-directory-summary">
        <article>
          <span>当前股票池</span>
          <strong>{data?.total.toLocaleString("zh-CN") || "—"}</strong>
          <small>行情日 {data?.tradeDate || "—"}</small>
        </article>
        <article>
          <span>市值过滤</span>
          <strong>
            {data?.excludedSmallCap.toLocaleString("zh-CN") || "—"}
          </strong>
          <small>低于 100 亿元</small>
        </article>
        <article>
          <span>ST 过滤</span>
          <strong>{data?.excludedST.toLocaleString("zh-CN") || "—"}</strong>
          <small>不进入列表与 AI 扫描</small>
        </article>
        <article>
          <span>本月扫描成本</span>
          <strong>¥{number(scan?.monthlySpentCny, 2)}</strong>
          <small>硬上限 ¥{number(scan?.monthlyBudgetCny, 0)}</small>
        </article>
      </div>

      <div className="market-scan-strip">
        <div>
          <span
            className={`status-dot ${scan?.lastError ? "is-warning" : ""}`}
          />
          <strong>
            {scan?.running ? scan.stage : "每周二、周五 02:30 自动扫描"}
          </strong>
          <small>
            上次 {dateTime(scan?.lastRun)} · 下次 {dateTime(scan?.nextRun)}
          </small>
        </div>
        <div
          className="market-scan-progress"
          aria-label={`扫描进度 ${progress.toFixed(0)}%`}
        >
          <span style={{ width: `${progress}%` }} />
        </div>
        <b>
          {scan?.processed || 0} / {scan?.total || data?.total || 0}
        </b>
      </div>

      <div className="market-filters">
        <label className="market-search">
          <span>搜索</span>
          <input
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setPage(1);
            }}
            placeholder="代码、名称、行业或实控人"
          />
        </label>
        <label>
          <span>板块</span>
          <select
            value={market}
            onChange={(event) => {
              setMarket(event.target.value);
              setPage(1);
            }}
          >
            <option value="">全部板块</option>
            {(data?.markets || []).map((value) => (
              <option key={value}>{value}</option>
            ))}
          </select>
        </label>
        <label>
          <span>行业</span>
          <select
            value={industry}
            onChange={(event) => {
              setIndustry(event.target.value);
              setPage(1);
            }}
          >
            <option value="">全部行业</option>
            {(data?.industries || []).map((value) => (
              <option key={value}>{value}</option>
            ))}
          </select>
        </label>
        <label>
          <span>评级</span>
          <select
            value={grade}
            onChange={(event) => {
              setGrade(event.target.value);
              setPage(1);
            }}
          >
            <option value="">全部评级</option>
            {(["A", "B", "C", "D", "N"] as MarketGrade[]).map((value) => (
              <option key={value} value={value}>
                {gradeLabel[value]}
              </option>
            ))}
          </select>
        </label>
        <label>
          <span>国资属性</span>
          <select
            value={stateCapital}
            onChange={(event) => {
              setStateCapital(event.target.value as StateCapitalFilter);
              setPage(1);
            }}
          >
            <option value="">全部企业</option>
            <option value="state">全部国资</option>
            <option value="central">中央国资</option>
            <option value="local">地方国资</option>
            <option value="non_state">非国资标记</option>
          </select>
        </label>
        <label>
          <span>排序</span>
          <select
            value={sort}
            onChange={(event) => {
              setSort(event.target.value as typeof sort);
              setPage(1);
            }}
          >
            <option value="marketValue">总市值</option>
            <option value="rating">质地评级</option>
            <option value="pe">PE TTM</option>
            <option value="pb">PB</option>
            <option value="dividend">股息率</option>
            <option value="change">当日涨跌</option>
          </select>
        </label>
        <button
          type="button"
          className="market-sort-direction"
          onClick={() => setDirection(direction === "desc" ? "asc" : "desc")}
        >
          {direction === "desc" ? "降序 ↓" : "升序 ↑"}
        </button>
      </div>

      <div className={`market-table-wrap ${loading ? "is-loading" : ""}`}>
        <table className="market-table">
          <thead>
            <tr>
              <th>评级</th>
              <th>标的</th>
              <th>板块 / 行业</th>
              <th>最新价</th>
              <th>涨跌</th>
              <th>总市值</th>
              <th>PE TTM</th>
              <th>PB</th>
              <th>股息率</th>
              <th>换手率</th>
              <th>扫描摘要</th>
            </tr>
          </thead>
          <tbody>
            {(data?.items || []).map((stock) => (
              <React.Fragment key={stock.code}>
                <MarketRow
                  stock={stock}
                  expanded={expanded === stock.code}
                  onToggle={() =>
                    setExpanded(expanded === stock.code ? "" : stock.code)
                  }
                />
                {expanded === stock.code && (
                  <MarketRatingDetail stock={stock} />
                )}
              </React.Fragment>
            ))}
          </tbody>
        </table>
        {!loading && !data?.items.length && (
          <div className="market-empty">没有符合当前条件的股票。</div>
        )}
      </div>

      <footer className="market-pagination">
        <span>
          共 {data?.total.toLocaleString("zh-CN") || 0} 只 · 每页 50 只
        </span>
        <div>
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => setPage(page - 1)}
          >
            上一页
          </button>
          <b>
            {page} / {totalPages}
          </b>
          <button
            type="button"
            disabled={page >= totalPages}
            onClick={() => setPage(page + 1)}
          >
            下一页
          </button>
        </div>
      </footer>
    </section>
  );
};

const MarketRow: React.FC<{
  stock: BackendMarketStock;
  expanded: boolean;
  onToggle: () => void;
}> = ({ stock, expanded, onToggle }) => {
  const rating = stock.rating;
  const grade = rating?.grade || "N";
  return (
    <tr
      className="market-stock-row"
      onClick={onToggle}
      onKeyDown={(event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          onToggle();
        }
      }}
      tabIndex={0}
      aria-expanded={expanded}
    >
      <td>
        <span className={`market-grade grade-${grade.toLowerCase()}`}>
          {grade}
        </span>
      </td>
      <td>
        <div className="market-stock-identity">
          <strong>{stock.name}</strong>
          <StateCapitalBadge stock={stock} />
        </div>
        <small>{stock.code}</small>
      </td>
      <td>
        <span>{stock.market}</span>
        <small>{stock.industry || "行业待补充"}</small>
      </td>
      <td>
        <strong>¥{number(stock.close)}</strong>
      </td>
      <td className={(stock.changePercent || 0) >= 0 ? "up" : "down"}>
        {stock.changePercent != null && stock.changePercent >= 0 ? "+" : ""}
        {number(stock.changePercent)}%
      </td>
      <td>{yi(stock.totalMarketValue)}</td>
      <td>{number(stock.peTtm)}</td>
      <td>{number(stock.pb)}</td>
      <td>{number(stock.dividendYield)}%</td>
      <td>{number(stock.turnoverRate)}%</td>
      <td className="market-summary-cell">
        <span>{rating?.summary || "等待 DeepSeek 双方法扫描"}</span>
        <b>{expanded ? "收起" : "展开"}</b>
      </td>
    </tr>
  );
};

const MarketRatingDetail: React.FC<{ stock: BackendMarketStock }> = ({
  stock,
}) => {
  const rating = stock.rating;
  return (
    <tr className="market-rating-row">
      <td colSpan={11}>
        {stock.stateCapitalType && (
          <div className="market-state-capital-detail">
            <StateCapitalBadge stock={stock} />
            <div>
              <strong>{stock.controller || "实际控制人名称待补充"}</strong>
              <small>
                Tushare 实控人企业性质：
                {stock.controllerType || "国资属性待补充"}
              </small>
            </div>
          </div>
        )}
        {!rating ? (
          <p>该标的尚未完成批量质地扫描，将在下一次计划任务中处理。</p>
        ) : (
          <div className="market-rating-detail">
            <div className="market-rating-verdict">
              <span
                className={`market-grade grade-${rating.grade.toLowerCase()}`}
              >
                {rating.grade}
              </span>
              <div>
                <strong>{gradeLabel[rating.grade]}</strong>
                <p>{rating.summary}</p>
              </div>
              <dl>
                <div>
                  <dt>盛京方法定位</dt>
                  <dd>{shengjingStageLabel[rating.shengjingStage]}</dd>
                  <small className="market-method-note">
                    {rating.shengjingReason}
                  </small>
                </div>
                <div>
                  <dt>张新民财务质量</dt>
                  <dd>{statusLabel[rating.zhangStatus]}</dd>
                </div>
                <div>
                  <dt>估值筛选</dt>
                  <dd>{statusLabel[rating.valuationZone]}</dd>
                </div>
                <div>
                  <dt>近期事件</dt>
                  <dd>{eventStatusLabel[rating.eventStatus]}</dd>
                </div>
                <div>
                  <dt>宏观环境</dt>
                  <dd>{statusLabel[rating.macroStatus]}</dd>
                </div>
                <div>
                  <dt>财务期</dt>
                  <dd>{rating.financialPeriod || "—"}</dd>
                </div>
              </dl>
            </div>
            <div className="market-rating-columns">
              <RatingList title="正面线索" items={rating.positiveSignals} />
              <RatingList title="风险线索" items={rating.riskSignals} />
              <RatingList title="证据缺口" items={rating.missingEvidence} />
            </div>
            <section className="market-context-evidence">
              <div>
                <h4>事件与宏观证据</h4>
                <span>{dateTime(rating.contextAsOf)}</span>
              </div>
              {rating.contextEvidence?.length ? (
                <ul>
                  {rating.contextEvidence.map((item) => (
                    <li key={item.id} data-impact={item.impact || "neutral"}>
                      <span>
                        {item.type === "announcement"
                          ? "公告"
                          : item.type === "news"
                            ? "新闻"
                            : "宏观"}
                      </span>
                      <div>
                        {item.url ? (
                          <a href={item.url} target="_blank" rel="noreferrer">
                            {item.title}
                          </a>
                        ) : (
                          <strong>{item.title}</strong>
                        )}
                        <p>
                          {item.reason ||
                            item.summary ||
                            "作为本轮评级的背景证据。"}
                        </p>
                        <small>
                          {item.source} · {item.date || "日期待核验"}
                        </small>
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p>本轮没有可验签的近期事件或宏观引用，评级已降低置信度。</p>
              )}
            </section>
            <p className="market-review-trigger">
              <strong>下一步：</strong>
              {rating.reviewTrigger || "等待下一期定期报告。"}
            </p>
          </div>
        )}
      </td>
    </tr>
  );
};

const StateCapitalBadge: React.FC<{ stock: BackendMarketStock }> = ({
  stock,
}) => {
  if (!stock.stateCapitalType || !stock.stateCapitalLabel) return null;
  const evidence = [stock.controllerType, stock.controller]
    .filter(Boolean)
    .join(" · ");
  return (
    <span
      className="state-capital-badge"
      data-level={stock.stateCapitalType}
      title={evidence ? `${stock.stateCapitalLabel}｜${evidence}` : undefined}
    >
      {stock.stateCapitalLabel}
    </span>
  );
};

const RatingList: React.FC<{ title: string; items: string[] }> = ({
  title,
  items,
}) => (
  <section>
    <h4>{title}</h4>
    {items.length ? (
      <ul>
        {items.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
    ) : (
      <p>暂无可核验证据</p>
    )}
  </section>
);
