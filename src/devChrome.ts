const STORAGE_KEY = "cny-warden-dev-storage";

export const installDevChromeMock = () => {
  if (typeof chrome !== "undefined" && chrome.storage?.local) return;

  const read = () => {
    try {
      return JSON.parse(localStorage.getItem(STORAGE_KEY) || "{}");
    } catch {
      return {};
    }
  };
  const write = (value: Record<string, unknown>) =>
    localStorage.setItem(STORAGE_KEY, JSON.stringify(value));

  if (
    location.search.includes("demo=1") &&
    !localStorage.getItem(STORAGE_KEY)
  ) {
    write({
      investments: [
        {
          id: "demo-1",
          code: "600519",
          name: "贵州茅台",
          type: "stock",
          amount: 100,
          averageCost: 1420,
          targetPercentage: 25,
          currentPrice: 1518.6,
          priceChange: 18.6,
          priceChangePercent: 1.24,
          sector: "消费",
          industry: "白酒",
        },
        {
          id: "demo-2",
          code: "510300",
          name: "沪深300ETF",
          type: "etf",
          amount: 30000,
          averageCost: 3.85,
          targetPercentage: 28,
          currentPrice: 4.21,
          priceChange: 0.05,
          priceChangePercent: 1.2,
          sector: "宽基指数",
          industry: "ETF",
        },
        {
          id: "demo-3",
          code: "000001",
          name: "平安银行",
          type: "stock",
          amount: 8000,
          averageCost: 10.2,
          targetPercentage: 18,
          currentPrice: 11.65,
          priceChange: -0.12,
          priceChangePercent: -1.02,
          sector: "金融",
          industry: "银行",
        },
        {
          id: "demo-4",
          code: "159915",
          name: "创业板ETF",
          type: "etf",
          amount: 25000,
          averageCost: 1.75,
          targetPercentage: 15,
          currentPrice: 1.92,
          priceChange: 0.03,
          priceChangePercent: 1.59,
          sector: "成长",
          industry: "ETF",
        },
        {
          id: "demo-5",
          code: "CASH",
          name: "现金",
          type: "cash",
          amount: 58000,
          averageCost: 1,
          targetPercentage: 14,
          currentPrice: 1,
          priceChange: 0,
          priceChangePercent: 0,
          sector: "现金",
          industry: "现金",
        },
      ],
      portfolioSnapshots: [
        {
          timestamp: "2026-08-05T01:30:00.000Z",
          totalValue: 458000,
          dayChange: 1200,
        },
        {
          timestamp: "2026-08-05T02:00:00.000Z",
          totalValue: 461500,
          dayChange: 1950,
        },
        {
          timestamp: "2026-08-05T02:30:00.000Z",
          totalValue: 459800,
          dayChange: 250,
        },
        {
          timestamp: "2026-08-05T03:00:00.000Z",
          totalValue: 466220,
          dayChange: 3150,
        },
      ],
      defaultSource: "failover",
    });
  }

  (globalThis as unknown as { chrome: unknown }).chrome = {
    storage: {
      local: {
        get: async (keys?: string | string[]) => {
          const data = read();
          if (!keys) return data;
          const requested = Array.isArray(keys) ? keys : [keys];
          return Object.fromEntries(
            requested
              .filter((key) => key in data)
              .map((key) => [key, data[key]]),
          );
        },
        set: async (next: Record<string, unknown>) =>
          write({ ...read(), ...next }),
      },
    },
    notifications: { create: async () => "dev-notification" },
  };
};
