import { BaseFinanceService } from "./base";
import { SecurityInfo, PriceData, SearchResult } from "./types";
import { FinanceServiceFactory, DataSource } from "./factory";

type ConcreteSource = Exclude<DataSource, "failover">;

export class FailoverFinanceService extends BaseFinanceService {
  private readonly fallbackOrder: ConcreteSource[] = [
    "eastmoney",
    "sina",
    "ths",
  ];
  private failureCount = new Map<ConcreteSource, number>();
  private failureTimeouts = new Map<
    ConcreteSource,
    ReturnType<typeof setTimeout>
  >();

  protected async fetchSecurityInfo(code: string): Promise<SecurityInfo> {
    return this.withFailover((service) => service.getSecurityInfo(code));
  }

  protected async fetchPriceData(code: string): Promise<PriceData> {
    return this.withFailover((service) => service.getPriceData(code, true));
  }

  protected async searchSecurities(query: string): Promise<SearchResult[]> {
    return this.withFailover((service) => service.search(query));
  }

  private async enabledSources(): Promise<
    Array<{ source: ConcreteSource; maxFailures: number; resetAfter: number }>
  > {
    const stored = await chrome.storage.local.get(["dataSources"]);
    const config = stored.dataSources as
      | Record<
          string,
          {
            enabled?: boolean;
            maxFailures?: number;
            failureResetInterval?: number;
          }
        >
      | undefined;
    const sources = this.fallbackOrder
      .filter((source) => config?.[source]?.enabled !== false)
      .map((source) => ({
        source,
        maxFailures: config?.[source]?.maxFailures || 3,
        resetAfter: config?.[source]?.failureResetInterval || 5 * 60 * 1000,
      }));
    return sources.length
      ? sources
      : [{ source: "eastmoney", maxFailures: 3, resetAfter: 5 * 60 * 1000 }];
  }

  private async withFailover<T>(
    operation: (service: BaseFinanceService) => Promise<T>,
  ): Promise<T> {
    const sources = await this.enabledSources();
    const errors: string[] = [];

    for (const { source, maxFailures, resetAfter } of sources) {
      if (
        (this.failureCount.get(source) || 0) >= maxFailures &&
        sources.length > 1
      )
        continue;
      try {
        const result = await operation(
          FinanceServiceFactory.getInstance(source),
        );
        this.recordSuccess(source);
        return result;
      } catch (error) {
        errors.push(
          `${source}: ${error instanceof Error ? error.message : "请求失败"}`,
        );
        this.recordFailure(source, resetAfter);
      }
    }
    throw new Error(`已启用的数据源均不可用（${errors.join("；")}）`);
  }

  private recordFailure(source: ConcreteSource, resetAfter: number) {
    this.failureCount.set(source, (this.failureCount.get(source) || 0) + 1);
    const existing = this.failureTimeouts.get(source);
    if (existing) clearTimeout(existing);
    this.failureTimeouts.set(
      source,
      setTimeout(() => {
        this.failureCount.delete(source);
        this.failureTimeouts.delete(source);
      }, resetAfter),
    );
  }

  private recordSuccess(source: ConcreteSource) {
    this.failureCount.delete(source);
    const timeout = this.failureTimeouts.get(source);
    if (timeout) clearTimeout(timeout);
    this.failureTimeouts.delete(source);
  }
}
