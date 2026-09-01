import React, { useState } from "react";
import { useConfigStore } from "../../store/configStore";
import { DataSource } from "../../services/factory";
import { LocalBackendClient } from "../../services/localBackend";

const dataSourceNames: Record<DataSource, string> = {
  ths: "同花顺",
  eastmoney: "东方财富",
  sina: "新浪财经",
  failover: "自动切换",
};

export const DataSourceConfig: React.FC = () => {
  const {
    defaultSource,
    dataSources,
    setDefaultSource,
    updateDataSourceConfig,
    tushareToken,
    researchProvider,
    setTushareToken,
    setResearchProvider,
    backendEnabled,
    backendBaseUrl,
    backendApiKey,
    setBackendEnabled,
    setBackendBaseUrl,
    setBackendApiKey,
    notificationsEnabled,
    priceAlertThreshold,
    rebalanceAlertThreshold,
    notificationCooldownMinutes,
    setNotificationsEnabled,
    setPriceAlertThreshold,
    setRebalanceAlertThreshold,
    setNotificationCooldownMinutes,
  } = useConfigStore();
  const [showToken, setShowToken] = useState(false);
  const [backendStatus, setBackendStatus] = useState<
    { kind: "idle" | "checking" | "ok" | "error"; message: string } | undefined
  >();

  const checkBackend = async () => {
    setBackendStatus({ kind: "checking", message: "正在检测本机服务…" });
    try {
      const health = await new LocalBackendClient({
        baseUrl: backendBaseUrl,
        apiKey: backendApiKey,
        timeoutMs: 4_000,
      }).health();
      setBackendStatus({
        kind: "ok",
        message: `连接正常 · Tushare ${
          health.tushareConfigured ? "已配置" : "未配置"
        } · 历史点 ${health.database?.historyPoints || 0}`,
      });
    } catch (reason) {
      setBackendStatus({
        kind: "error",
        message: reason instanceof Error ? reason.message : "无法连接本机服务",
      });
    }
  };

  return (
    <section
      id="data-settings"
      className="data-settings"
      aria-labelledby="data-settings-title"
    >
      <div className="section-kicker">DATA ROUTING</div>
      <h2 id="data-settings-title">数据设置</h2>
      <div className="settings-columns">
        <div className="settings-block backend-settings">
          <h3>本机数据服务</h3>
          <p>
            统一代理行情、基金净值、公告和研究指标，并在 SQLite
            中缓存历史数据。服务不可用时自动回退到扩展直连。
          </p>
          <label className="inline-check">
            <input
              type="checkbox"
              checked={backendEnabled}
              onChange={(event) => setBackendEnabled(event.target.checked)}
            />
            <span>优先使用本机 Go 后端</span>
          </label>
          <label>
            服务地址
            <input
              type="url"
              value={backendBaseUrl}
              onChange={(event) => setBackendBaseUrl(event.target.value)}
              placeholder="http://127.0.0.1:17830"
              spellCheck={false}
            />
          </label>
          <label>
            API Key（可选）
            <input
              type="password"
              value={backendApiKey}
              onChange={(event) => setBackendApiKey(event.target.value)}
              placeholder="仅在后端启用访问密钥时填写"
              autoComplete="off"
            />
          </label>
          <button
            type="button"
            className="secondary-action"
            onClick={() => void checkBackend()}
            disabled={backendStatus?.kind === "checking"}
          >
            {backendStatus?.kind === "checking" ? "检测中…" : "检测连接"}
          </button>
          {backendStatus && backendStatus.kind !== "idle" && (
            <div
              className={`backend-status ${backendStatus.kind}`}
              role={backendStatus.kind === "error" ? "alert" : "status"}
            >
              {backendStatus.message}
            </div>
          )}
        </div>
        <div className="settings-block">
          <h3>实时行情</h3>
          <p>用于搜索、最新价和涨跌幅。建议使用自动切换。</p>
          <label>
            默认行情源
            <select
              value={defaultSource}
              onChange={(event) =>
                setDefaultSource(event.target.value as DataSource)
              }
            >
              {Object.entries(dataSourceNames).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </label>
          <div className="source-toggles">
            {(
              Object.entries(dataSources).filter(
                ([source]) => source !== "failover",
              ) as Array<[DataSource, (typeof dataSources)[DataSource]]>
            ).map(([source, config]) => (
              <label key={source}>
                <input
                  type="checkbox"
                  checked={config.enabled}
                  onChange={(event) =>
                    updateDataSourceConfig(source, {
                      enabled: event.target.checked,
                    })
                  }
                />
                <span>{dataSourceNames[source]}</span>
                <small>{source === defaultSource ? "当前默认" : "备用"}</small>
              </label>
            ))}
          </div>
        </div>
        <div className="settings-block research-settings">
          <h3>研究数据</h3>
          <p>
            Tushare
            用于估值、财务指标和宏观数据；公司公告使用免费的东方财富公开接口，无需
            Token。启用本机后端时，建议只在服务端环境变量中配置 Token。
          </p>
          <label>
            研究数据源
            <select
              value={researchProvider}
              onChange={(event) =>
                setResearchProvider(
                  event.target.value as "disabled" | "tushare",
                )
              }
            >
              <option value="disabled">暂不启用</option>
              <option value="tushare">Tushare Pro</option>
            </select>
          </label>
          <label>
            Tushare Token
            <div className="token-input">
              <input
                type={showToken ? "text" : "password"}
                value={tushareToken}
                onChange={(event) => setTushareToken(event.target.value)}
                placeholder="粘贴个人 Token"
                autoComplete="off"
              />
              <button
                type="button"
                className="text-button"
                onClick={() => setShowToken((value) => !value)}
              >
                {showToken ? "隐藏" : "显示"}
              </button>
            </div>
          </label>
          <div className="privacy-note">
            <strong>本地存储提示</strong>
            <span>
              此处 Token
              仅作为后端离线时的直连回退，不会进入组合导出文件。常规使用请留空，改在
              server/.env 中设置 TUSHARE_TOKEN，避免密钥进入扩展存储。
            </span>
          </div>
          <div className="source-links">
            <a
              href="https://tushare.pro/document/1?doc_id=40"
              target="_blank"
              rel="noreferrer"
            >
              HTTP 接口说明
            </a>
            <a
              href="https://tushare.pro/document/2?doc_id=32"
              target="_blank"
              rel="noreferrer"
            >
              每日指标权限
            </a>
            <a
              href="https://www.cninfo.com.cn/new/commonUrl?url=disclosure%2Flist%2Fnotice"
              target="_blank"
              rel="noreferrer"
            >
              法定信息披露平台
            </a>
          </div>
        </div>
        <div className="settings-block alert-settings">
          <h3>预警通知</h3>
          <p>
            行情刷新后按变化幅度提醒；持仓市值偏离目标时发送再平衡提示。所有通知只在本机生成。
          </p>
          <label className="inline-check">
            <input
              type="checkbox"
              checked={notificationsEnabled}
              onChange={(event) =>
                setNotificationsEnabled(event.target.checked)
              }
            />
            <span>启用 Chrome 通知</span>
          </label>
          <label>
            单次价格变化阈值（%）
            <input
              type="number"
              min="0.1"
              max="50"
              step="0.1"
              value={priceAlertThreshold}
              disabled={!notificationsEnabled}
              onChange={(event) =>
                setPriceAlertThreshold(
                  Math.max(0.1, Number(event.target.value) || 0.1),
                )
              }
            />
          </label>
          <label>
            目标权重偏离阈值（%）
            <input
              type="number"
              min="0.5"
              max="50"
              step="0.5"
              value={rebalanceAlertThreshold}
              disabled={!notificationsEnabled}
              onChange={(event) =>
                setRebalanceAlertThreshold(
                  Math.max(0.5, Number(event.target.value) || 0.5),
                )
              }
            />
          </label>
          <label>
            同一标的静默时间（分钟）
            <input
              type="number"
              min="5"
              max="1440"
              step="5"
              value={notificationCooldownMinutes}
              disabled={!notificationsEnabled}
              onChange={(event) =>
                setNotificationCooldownMinutes(
                  Math.max(5, Number(event.target.value) || 5),
                )
              }
            />
          </label>
          <div className="privacy-note">
            <strong>避免噪声</strong>
            <span>
              价格通知按同一标的静默；再平衡通知全组合 6 小时内最多一次。
            </span>
          </div>
        </div>
      </div>
    </section>
  );
};
