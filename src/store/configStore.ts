import { create } from "zustand";
import { DataSource } from "../services/factory";

interface DataSourceConfig {
  source: DataSource;
  maxFailures: number;
  failureResetInterval: number; // 毫秒
  enabled: boolean;
}

interface ConfigState {
  theme: "light" | "dark";
  setTheme: (theme: "light" | "dark") => void;
  defaultSource: DataSource;
  dataSources: Record<DataSource, DataSourceConfig>;
  setDefaultSource: (source: DataSource) => void;
  updateDataSourceConfig: (
    source: DataSource,
    config: Partial<DataSourceConfig>,
  ) => void;
  loadConfig: () => Promise<void>;
  tushareToken: string;
  researchProvider: "disabled" | "tushare";
  setTushareToken: (token: string) => void;
  setResearchProvider: (provider: "disabled" | "tushare") => void;
  backendEnabled: boolean;
  backendBaseUrl: string;
  backendApiKey: string;
  setBackendEnabled: (enabled: boolean) => void;
  setBackendBaseUrl: (url: string) => void;
  setBackendApiKey: (apiKey: string) => void;
  notificationsEnabled: boolean;
  priceAlertThreshold: number;
  rebalanceAlertThreshold: number;
  notificationCooldownMinutes: number;
  setNotificationsEnabled: (enabled: boolean) => void;
  setPriceAlertThreshold: (threshold: number) => void;
  setRebalanceAlertThreshold: (threshold: number) => void;
  setNotificationCooldownMinutes: (minutes: number) => void;
}

const defaultConfig: Record<DataSource, DataSourceConfig> = {
  eastmoney: {
    source: "eastmoney",
    maxFailures: 3,
    failureResetInterval: 5 * 60 * 1000,
    enabled: true,
  },
  ths: {
    source: "ths",
    maxFailures: 3,
    failureResetInterval: 5 * 60 * 1000,
    enabled: false, // 禁用同花顺
  },
  sina: {
    source: "sina",
    maxFailures: 3,
    failureResetInterval: 5 * 60 * 1000,
    enabled: true,
  },
  failover: {
    source: "failover",
    maxFailures: 3,
    failureResetInterval: 5 * 60 * 1000,
    enabled: true,
  },
};

export const useConfigStore = create<ConfigState>((set) => ({
  theme: "light",
  defaultSource: "failover",
  dataSources: defaultConfig,
  tushareToken: "",
  researchProvider: "disabled",
  backendEnabled: true,
  backendBaseUrl: "http://127.0.0.1:17830",
  backendApiKey: "",
  notificationsEnabled: true,
  priceAlertThreshold: 2,
  rebalanceAlertThreshold: 5,
  notificationCooldownMinutes: 30,

  setTheme: (theme) => {
    set({ theme });
    chrome.storage.local.set({ theme });
  },

  setDefaultSource: (source) => {
    set((state) => {
      const dataSources =
        source === "failover"
          ? state.dataSources
          : {
              ...state.dataSources,
              [source]: { ...state.dataSources[source], enabled: true },
            };
      chrome.storage.local.set({ defaultSource: source, dataSources });
      return { defaultSource: source, dataSources };
    });
  },

  updateDataSourceConfig: (source, config) => {
    set((state) => {
      const newConfig = {
        ...state.dataSources,
        [source]: {
          ...state.dataSources[source],
          ...config,
        },
      };
      chrome.storage.local.set({ dataSources: newConfig });
      return { dataSources: newConfig };
    });
  },

  setTushareToken: (tushareToken) => {
    set({ tushareToken });
    chrome.storage.local.set({ tushareToken });
  },

  setResearchProvider: (researchProvider) => {
    set({ researchProvider });
    chrome.storage.local.set({ researchProvider });
  },

  setBackendEnabled: (backendEnabled) => {
    set({ backendEnabled });
    chrome.storage.local.set({ backendEnabled });
  },

  setBackendBaseUrl: (backendBaseUrl) => {
    set({ backendBaseUrl });
    chrome.storage.local.set({ backendBaseUrl });
  },

  setBackendApiKey: (backendApiKey) => {
    set({ backendApiKey });
    chrome.storage.local.set({ backendApiKey });
  },

  setNotificationsEnabled: (notificationsEnabled) => {
    set({ notificationsEnabled });
    chrome.storage.local.set({ notificationsEnabled });
  },

  setPriceAlertThreshold: (priceAlertThreshold) => {
    set({ priceAlertThreshold });
    chrome.storage.local.set({ priceAlertThreshold });
  },

  setRebalanceAlertThreshold: (rebalanceAlertThreshold) => {
    set({ rebalanceAlertThreshold });
    chrome.storage.local.set({ rebalanceAlertThreshold });
  },

  setNotificationCooldownMinutes: (notificationCooldownMinutes) => {
    set({ notificationCooldownMinutes });
    chrome.storage.local.set({ notificationCooldownMinutes });
  },

  loadConfig: async () => {
    const result = await chrome.storage.local.get([
      "theme",
      "defaultSource",
      "dataSources",
      "tushareToken",
      "researchProvider",
      "backendEnabled",
      "backendBaseUrl",
      "backendApiKey",
      "notificationsEnabled",
      "priceAlertThreshold",
      "rebalanceAlertThreshold",
      "notificationCooldownMinutes",
    ]);
    set({
      theme: result.theme === "dark" ? "dark" : "light",
      defaultSource: result.defaultSource || "failover",
      dataSources: result.dataSources || defaultConfig,
      tushareToken: result.tushareToken || "",
      researchProvider: result.researchProvider || "disabled",
      backendEnabled: result.backendEnabled !== false,
      backendBaseUrl: result.backendBaseUrl || "http://127.0.0.1:17830",
      backendApiKey: result.backendApiKey || "",
      notificationsEnabled: result.notificationsEnabled !== false,
      priceAlertThreshold:
        Number.isFinite(result.priceAlertThreshold) &&
        result.priceAlertThreshold > 0
          ? result.priceAlertThreshold
          : 2,
      rebalanceAlertThreshold:
        Number.isFinite(result.rebalanceAlertThreshold) &&
        result.rebalanceAlertThreshold > 0
          ? result.rebalanceAlertThreshold
          : 5,
      notificationCooldownMinutes:
        Number.isFinite(result.notificationCooldownMinutes) &&
        result.notificationCooldownMinutes >= 5
          ? result.notificationCooldownMinutes
          : 30,
    });
  },
}));
