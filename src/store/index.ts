import { create } from "zustand";
import {
  BackendInvestment,
  LocalBackendClient,
} from "../services/localBackend";
import { SecurityType } from "../services/types";
import { useConfigStore } from "./configStore";
import { Investment, PortfolioSnapshot } from "./types";

export type { Investment } from "./types";
export type InvestmentType = SecurityType;
export type PortfolioPersistenceState =
  | "loading"
  | "backend"
  | "syncing"
  | "offline"
  | "error";

const normalizeInvestment = (investment: Investment): Investment => {
  const code = String(investment.code || "")
    .toUpperCase()
    .replace(/^(SH|SZ|BJ)/, "")
    .replace(/\.(SH|SZ|BJ)$/, "");
  // 旧版东方财富分类规则会把深市 001/002/003 股票保存成基金。
  const type =
    investment.type === "fund" && /^(001|002|003)\d{3}$/.test(code)
      ? "stock"
      : investment.type;
  const parsedLastUpdate = investment.lastUpdate
    ? new Date(investment.lastUpdate)
    : undefined;
  return {
    ...investment,
    code,
    type,
    lastUpdate:
      parsedLastUpdate && !Number.isNaN(parsedLastUpdate.getTime())
        ? parsedLastUpdate
        : undefined,
  };
};

const normalizeInvestments = (investments: Investment[] | undefined) =>
  (investments || []).map(normalizeInvestment);

const serializeInvestments = (investments: Investment[]): BackendInvestment[] =>
  investments.map((investment) => ({
    ...investment,
    lastUpdate:
      investment.lastUpdate &&
      !Number.isNaN(new Date(investment.lastUpdate).getTime())
      ? new Date(investment.lastUpdate).toISOString()
      : undefined,
  }));

const backendClient = () => {
  const config = useConfigStore.getState();
  if (!config.backendEnabled) throw new Error("本机后端已禁用");
  return new LocalBackendClient({
    baseUrl: config.backendBaseUrl,
    apiKey: config.backendApiKey,
    timeoutMs: 15_000,
  });
};

interface InvestmentStore {
  investments: Investment[];
  snapshots: PortfolioSnapshot[];
  persistenceState: PortfolioPersistenceState;
  persistenceMessage: string;
  backendRevision: number;
  addInvestment: (investment: Omit<Investment, "id">) => void;
  addInvestments: (investments: Array<Omit<Investment, "id">>) => void;
  removeInvestment: (id: string) => void;
  updateInvestment: (id: string, investment: Partial<Investment>) => void;
  updateMarketData: (
    updates: Array<{ id: string; data: Partial<Investment> }>,
    snapshot?: PortfolioSnapshot,
  ) => void;
  loadInvestments: () => Promise<void>;
  retryBackendSync: () => Promise<boolean>;
  exportInvestments: () => Promise<void>;
  importInvestments: (data: Investment[], replace: boolean) => Promise<void>;
}

export const useInvestmentStore = create<InvestmentStore>((set, get) => {
  let syncTimer: ReturnType<typeof globalThis.setTimeout> | undefined;
  let syncInFlight = false;
  let syncRequested = false;

  const mirrorLocal = async (
    investments: Investment[],
    pendingSync: boolean,
    snapshots?: PortfolioSnapshot[],
  ) => {
    await chrome.storage.local.set({
      investments,
      portfolioPendingSync: pendingSync,
      ...(snapshots ? { portfolioSnapshots: snapshots } : {}),
    });
  };

  const flushBackend = async (): Promise<boolean> => {
    if (syncTimer != null) {
      globalThis.clearTimeout(syncTimer);
      syncTimer = undefined;
    }
    if (syncInFlight) {
      syncRequested = true;
      return false;
    }

    syncInFlight = true;
    let success = false;
    try {
      do {
        syncRequested = false;
        const snapshot = get().investments;
        const response = await backendClient().savePortfolio(
          serializeInvestments(snapshot),
        );
        success = true;
        if (get().investments !== snapshot) {
          syncRequested = true;
          continue;
        }
        const investments = normalizeInvestments(
          response.investments as unknown as Investment[],
        );
        set({
          investments,
          persistenceState: "backend",
          persistenceMessage: `后端主账本 · 版本 ${response.revision}`,
          backendRevision: response.revision,
        });
        await mirrorLocal(investments, false);
      } while (syncRequested);
    } catch (reason) {
      const message =
        reason instanceof Error ? reason.message : "后端组合保存失败";
      set({
        persistenceState: "error",
        persistenceMessage: `待同步 · ${message}`,
      });
      await mirrorLocal(get().investments, true);
      success = false;
    } finally {
      syncInFlight = false;
    }
    return success && !syncRequested;
  };

  const queueBackendSync = (
    investments: Investment[],
    snapshots?: PortfolioSnapshot[],
    delay = 420,
  ) => {
    set({
      investments,
      ...(snapshots ? { snapshots } : {}),
      persistenceState: "syncing",
      persistenceMessage: "正在同步后端主账本…",
    });
    void mirrorLocal(investments, true, snapshots);
    syncRequested = true;
    if (syncTimer != null) globalThis.clearTimeout(syncTimer);
    syncTimer = globalThis.setTimeout(() => {
      syncTimer = undefined;
      void flushBackend();
    }, delay);
  };

  return {
    investments: [],
    snapshots: [],
    persistenceState: "loading",
    persistenceMessage: "正在读取后端主账本…",
    backendRevision: 0,

    addInvestment: (investment) => {
      const newInvestment = normalizeInvestment({
        ...investment,
        id:
          typeof crypto !== "undefined" && crypto.randomUUID
            ? crypto.randomUUID()
            : `${Date.now()}-${Math.random().toString(36).slice(2)}`,
      });
      queueBackendSync([...get().investments, newInvestment], undefined, 0);
    },

    addInvestments: (items) => {
      const timestamp = Date.now();
      const additions = items.map((investment, index) =>
        normalizeInvestment({
          ...investment,
          id:
            typeof crypto !== "undefined" && crypto.randomUUID
              ? crypto.randomUUID()
              : `${timestamp}-${index}-${Math.random().toString(36).slice(2)}`,
        }),
      );
      queueBackendSync([...get().investments, ...additions], undefined, 0);
    },

    removeInvestment: (id) => {
      queueBackendSync(
        get().investments.filter((investment) => investment.id !== id),
        undefined,
        0,
      );
    },

    updateInvestment: (id, investment) => {
      queueBackendSync(
        get().investments.map((item) =>
          item.id === id
            ? normalizeInvestment({ ...item, ...investment })
            : item,
        ),
      );
    },

    updateMarketData: (updates, snapshot) => {
      const updateMap = new Map(updates.map((item) => [item.id, item.data]));
      const investments = get().investments.map((investment) => {
        const data = updateMap.get(investment.id);
        return data
          ? normalizeInvestment({ ...investment, ...data })
          : investment;
      });
      const snapshots = snapshot
        ? [...get().snapshots, snapshot].slice(-240)
        : get().snapshots;
      queueBackendSync(investments, snapshots, 250);
    },

    loadInvestments: async () => {
      set({
        persistenceState: "loading",
        persistenceMessage: "正在读取后端主账本…",
      });
      const local = await chrome.storage.local.get([
        "investments",
        "portfolioSnapshots",
        "portfolioPendingSync",
      ]);
      const localInvestments = normalizeInvestments(local.investments);
      const snapshots = (local.portfolioSnapshots || []).map(
        (snapshot: PortfolioSnapshot) => ({
          ...snapshot,
          timestamp: new Date(snapshot.timestamp),
        }),
      );
      const config = useConfigStore.getState();
      if (!config.backendEnabled) {
        set({
          investments: localInvestments,
          snapshots,
          persistenceState: "offline",
          persistenceMessage: "本地镜像 · 后端已禁用",
        });
        return;
      }

      try {
        const client = backendClient();
        const remote = await client.getPortfolio();
        if (local.portfolioPendingSync || !remote.initialized) {
          const migrated = await client.savePortfolio(
            serializeInvestments(localInvestments),
          );
          const investments = normalizeInvestments(
            migrated.investments as unknown as Investment[],
          );
          set({
            investments,
            snapshots,
            persistenceState: "backend",
            persistenceMessage: remote.initialized
              ? `待同步变更已恢复 · 版本 ${migrated.revision}`
              : `已迁移至后端 · 版本 ${migrated.revision}`,
            backendRevision: migrated.revision,
          });
          await mirrorLocal(investments, false);
          return;
        }

        const investments = normalizeInvestments(
          remote.investments as unknown as Investment[],
        );
        set({
          investments,
          snapshots,
          persistenceState: "backend",
          persistenceMessage: `后端主账本 · 版本 ${remote.revision}`,
          backendRevision: remote.revision,
        });
        await mirrorLocal(investments, false);
      } catch (reason) {
        const message =
          reason instanceof Error ? reason.message : "后端组合读取失败";
        set({
          investments: localInvestments,
          snapshots,
          persistenceState: "offline",
          persistenceMessage: `本地镜像 · ${message}`,
        });
      }
    },

    retryBackendSync: async () => {
      syncRequested = true;
      set({
        persistenceState: "syncing",
        persistenceMessage: "正在重试后端同步…",
      });
      return flushBackend();
    },

    exportInvestments: async () => {
      const data = {
        version: "2.0",
        storage: "backend-primary",
        exportDate: new Date().toISOString(),
        investments: serializeInvestments(get().investments),
      };
      const blob = new Blob([JSON.stringify(data, null, 2)], {
        type: "application/json",
      });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = `portfolio-export-${new Date().toISOString().split("T")[0]}.json`;
      document.body.appendChild(anchor);
      anchor.click();
      document.body.removeChild(anchor);
      URL.revokeObjectURL(url);
    },

    importInvestments: async (data, replace) => {
      const imported = normalizeInvestments(
        data.map((investment, index) => ({
          ...investment,
          id:
            investment.id ||
            `${Date.now()}-${index}-${Math.random().toString(36).slice(2)}`,
        })),
      );
      const investments = replace
        ? imported
        : [
            ...get().investments,
            ...imported.filter(
              (incoming) =>
                !get().investments.some(
                  (existing) => existing.code === incoming.code,
                ),
            ),
          ];
      queueBackendSync(investments, undefined, 0);
      const saved = await flushBackend();
      if (!saved) {
        throw new Error("数据已保存在本地待同步队列，但后端暂未确认");
      }
    },
  };
});
