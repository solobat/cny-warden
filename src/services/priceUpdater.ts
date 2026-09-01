import { FinanceServiceFactory } from "./factory";
import { useInvestmentStore } from "../store";
import { MarketTimeService } from "./marketTime";
import { NotificationService } from "./notification";
import { useConfigStore } from "../store/configStore";
import {
  BackendClassification,
  BackendQuote,
  LocalBackendClient,
} from "./localBackend";
import { SecurityType } from "./types";

export class PriceUpdater {
  private static instance: PriceUpdater;
  private timer: NodeJS.Timeout | null = null;
  private isUpdating = false;
  private marketTimeService: MarketTimeService;
  private notificationService: NotificationService;

  private constructor() {
    this.marketTimeService = MarketTimeService.getInstance();
    this.notificationService = NotificationService.getInstance();
  }

  static getInstance(): PriceUpdater {
    if (!PriceUpdater.instance) {
      PriceUpdater.instance = new PriceUpdater();
    }
    return PriceUpdater.instance;
  }

  isMarketOpen() {
    return this.marketTimeService.isMarketOpen();
  }

  async refreshNow(force = false, assetTypes?: SecurityType[]) {
    if (this.isUpdating)
      return { updated: 0, failed: 0, timestamp: new Date() };
    this.isUpdating = true;
    const store = useInvestmentStore.getState();
    const financeService = FinanceServiceFactory.getInstance();
    const investments = store.investments.filter(
      (investment) =>
        investment.code &&
        (!assetTypes || assetTypes.includes(investment.type)),
    );

    try {
      const config = useConfigStore.getState();
      const backendQuotes = new Map<string, BackendQuote>();
      const classifications = new Map<string, BackendClassification>();
      let backendClient: LocalBackendClient | null = null;
      if (config.backendEnabled && investments.length > 0) {
        try {
          backendClient = new LocalBackendClient({
            baseUrl: config.backendBaseUrl,
            apiKey: config.backendApiKey,
          });
          const response = await backendClient.getQuotes(
            investments.map((investment) => ({
              code: investment.code,
              type: investment.type,
            })),
            force,
          );
          response.items.forEach((quote) =>
            backendQuotes.set(quote.code.toUpperCase(), quote),
          );
        } catch (reason) {
          console.warn(
            "Local backend unavailable, using direct sources:",
            reason,
          );
        }
      }
      const genericSectors = new Set(["沪A", "深A", "京A", "A股", "股票"]);
      const classificationTargets = investments.filter(
        (investment) =>
          investment.type === "stock" &&
          (!investment.industry ||
            !investment.sector ||
            genericSectors.has(investment.sector)),
      );
      if (backendClient && classificationTargets.length > 0) {
        try {
          const items = await backendClient.getClassifications(
            classificationTargets.map((investment) => investment.code),
          );
          items.forEach((item) =>
            classifications.set(item.code.toUpperCase(), item),
          );
        } catch (reason) {
          console.warn("Failed to enrich stock classifications:", reason);
        }
      }
      const results = await Promise.all(
        investments.map(async (investment) => {
          try {
            const backendQuote = backendQuotes.get(
              investment.code.toUpperCase(),
            );
            const priceData =
              investment.type === "cash"
                ? {
                    price: 1,
                    change: 0,
                    changePercent: 0,
                    high: 1,
                    low: 1,
                    timestamp: new Date(),
                  }
                : backendQuote
                  ? {
                      price: backendQuote.price,
                      change: backendQuote.change,
                      changePercent: backendQuote.changePercent,
                      high: backendQuote.high || 0,
                      low: backendQuote.low || 0,
                      timestamp: new Date(backendQuote.asOf),
                    }
                  : await financeService.getPriceData(investment.code, force);
            const oldPrice = investment.currentPrice;
            const classification = classifications.get(
              investment.code.toUpperCase(),
            );

            if (
              oldPrice &&
              oldPrice !== priceData.price &&
              investment.type !== "cash"
            ) {
              await this.notificationService.sendPriceChangeNotification({
                investment,
                oldPrice,
                newPrice: priceData.price,
                changePercent: ((priceData.price - oldPrice) / oldPrice) * 100,
              });
            }

            return {
              id: investment.id,
              data: {
                currentPrice: priceData.price,
                priceChange: priceData.change,
                priceChangePercent: priceData.changePercent,
                dayHigh: priceData.high,
                dayLow: priceData.low,
                lastUpdate: priceData.timestamp,
                priceKind:
                  backendQuote?.priceKind ||
                  (investment.type === "cash" ? "fixed" : "trade"),
                priceSource:
                  backendQuote?.source ||
                  (investment.type === "cash" ? "local" : "direct"),
                priceStale: backendQuote?.stale || false,
                priceStaleReason: backendQuote?.staleReason,
                industry: investment.industry || classification?.industry,
                sector:
                  investment.sector && !genericSectors.has(investment.sector)
                    ? investment.sector
                    : classification?.sector || investment.sector,
              },
            };
          } catch (error) {
            console.error(
              `Failed to update price for ${investment.code}:`,
              error,
            );
            return null;
          }
        }),
      );

      const updates = results.filter(
        (result): result is NonNullable<typeof result> => Boolean(result),
      );
      const updateMap = new Map(updates.map((item) => [item.id, item.data]));
      let totalValue = 0;
      let dayChange = 0;
      store.investments.forEach((investment) => {
        const next = updateMap.get(investment.id);
        const price = next?.currentPrice ?? investment.currentPrice ?? 0;
        const change = next?.priceChange ?? investment.priceChange ?? 0;
        totalValue += price * investment.amount;
        dayChange += change * investment.amount;
      });
      const timestamp = new Date();
      const latestSnapshot = store.snapshots[store.snapshots.length - 1];
      const shouldSnapshot =
        !latestSnapshot ||
        timestamp.getTime() - new Date(latestSnapshot.timestamp).getTime() >=
          5 * 60 * 1000;
      store.updateMarketData(
        updates,
        shouldSnapshot ? { timestamp, totalValue, dayChange } : undefined,
      );
      if (shouldSnapshot && backendClient) {
        try {
          await backendClient.savePortfolioSnapshot({
            capturedAt: timestamp.toISOString(),
            totalValue,
            dayChange,
            positionCount: store.investments.length,
          });
        } catch (reason) {
          console.warn("Failed to persist backend portfolio snapshot:", reason);
        }
      }
      return {
        updated: updates.length,
        failed: results.length - updates.length,
        timestamp,
      };
    } finally {
      this.isUpdating = false;
    }
  }

  start() {
    if (this.timer) {
      return; // 已经在运行
    }

    // 立即执行一次更新
    this.refreshNow();

    // 设置定时器
    this.scheduleNextUpdate();
  }

  stop() {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = null;
    }
  }

  private scheduleNextUpdate() {
    const interval = this.marketTimeService.getNextUpdateInterval();
    this.timer = setTimeout(() => {
      if (this.marketTimeService.isMarketOpen()) {
        this.refreshNow();
      }
      this.scheduleNextUpdate();
    }, interval);
  }
}
