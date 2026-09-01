import "./onInstalled.ts";
import "./onStorageChanged.ts";
import { PriceUpdater } from "../services/priceUpdater";
import { useInvestmentStore } from "../store";
import { useConfigStore } from "../store/configStore";
import { FinanceServiceFactory } from "../services/factory";

// 初始化价格更新服务
const priceUpdater = PriceUpdater.getInstance();

const ensureRefreshAlarms = () => {
  chrome.alarms.create("refresh-market-data", { periodInMinutes: 1 });
  chrome.alarms.create("refresh-fund-nav", { periodInMinutes: 30 });
};

// 监听扩展安装或更新
chrome.runtime.onInstalled.addListener(() => {
  console.log("Extension installed or updated");
  void useConfigStore
    .getState()
    .loadConfig()
    .then(() => useInvestmentStore.getState().loadInvestments());
  // 启动价格更新服务
  ensureRefreshAlarms();
});

// 监听扩展启动
chrome.runtime.onStartup.addListener(() => {
  console.log("Extension started");
  void useConfigStore
    .getState()
    .loadConfig()
    .then(() => useInvestmentStore.getState().loadInvestments());
  // 启动价格更新服务
  ensureRefreshAlarms();
});

// 监听扩展关闭
chrome.runtime.onSuspend.addListener(() => {
  console.log("Extension suspended");
  // 停止价格更新服务
  priceUpdater.stop();
});

chrome.alarms.onAlarm.addListener(async (alarm) => {
  if (alarm.name !== "refresh-market-data" && alarm.name !== "refresh-fund-nav")
    return;
  await useConfigStore.getState().loadConfig();
  await useInvestmentStore.getState().loadInvestments();
  FinanceServiceFactory.setDefaultSource(
    useConfigStore.getState().defaultSource,
  );
  if (alarm.name === "refresh-fund-nav") {
    await priceUpdater.refreshNow(false, ["fund"]);
  } else if (priceUpdater.isMarketOpen()) {
    await priceUpdater.refreshNow(true);
  }
});

ensureRefreshAlarms();
