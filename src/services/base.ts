import { SecurityInfo, PriceData, SearchResult } from "./types";

export abstract class BaseFinanceService {
  protected cache: Map<string, SecurityInfo> = new Map();
  protected priceCache: Map<string, PriceData> = new Map();
  protected cacheTimeout = 30 * 1000; // 前台行情最多缓存30秒

  protected abstract fetchSecurityInfo(code: string): Promise<SecurityInfo>;
  protected abstract fetchPriceData(code: string): Promise<PriceData>;
  protected abstract searchSecurities(query: string): Promise<SearchResult[]>;

  public async getSecurityInfo(code: string): Promise<SecurityInfo> {
    const cached = this.cache.get(code);
    if (
      cached &&
      cached.lastUpdate &&
      Date.now() - cached.lastUpdate.getTime() < this.cacheTimeout
    ) {
      return cached;
    }

    const info = await this.fetchSecurityInfo(code);
    this.cache.set(code, info);
    return info;
  }

  public async getPriceData(code: string, force = false): Promise<PriceData> {
    const cached = this.priceCache.get(code);
    if (
      !force &&
      cached &&
      cached.timestamp &&
      Date.now() - cached.timestamp.getTime() < this.cacheTimeout
    ) {
      return cached;
    }

    const priceData = await this.fetchPriceData(code);
    this.priceCache.set(code, priceData);
    return priceData;
  }

  public async search(query: string): Promise<SearchResult[]> {
    return this.searchSecurities(query);
  }

  protected parseStockCode(code: string): { market: string; pureCode: string } {
    const normalized = code.trim().toLowerCase();
    const suffixMatch = normalized.match(/^(.+)\.(sh|sz|bj|hk)$/);
    if (suffixMatch)
      return { market: suffixMatch[2], pureCode: suffixMatch[1] };
    if (normalized.startsWith("hk"))
      return { market: "hk", pureCode: normalized.slice(2) };
    if (
      normalized.startsWith("sh") ||
      normalized.startsWith("sz") ||
      normalized.startsWith("bj")
    ) {
      return { market: normalized.slice(0, 2), pureCode: normalized.slice(2) };
    }
    if (/^(11|5|6)/.test(normalized)) {
      return { market: "sh", pureCode: normalized };
    } else if (/^(12|0|1|2|3)/.test(normalized)) {
      return { market: "sz", pureCode: normalized };
    } else if (/^[489]/.test(normalized)) {
      return { market: "bj", pureCode: normalized };
    }
    return { market: "", pureCode: normalized };
  }
}
