import { BaseFinanceService } from "./base";
import { SecurityInfo, PriceData, SearchResult, SecurityType } from "./types";

export class EastMoneyFinanceService extends BaseFinanceService {
  private readonly quoteApi = "https://push2.eastmoney.com/api/qt/stock/get";
  private readonly searchApi =
    "https://searchapi.eastmoney.com/api/suggest/get";

  private async getSectorAndIndustry(
    code: string,
  ): Promise<{ sector: string; industry: string }> {
    const { market, pureCode } = this.parseStockCode(code);
    const fullCode = this.getFullCode(market, pureCode);

    try {
      const response = await fetch(
        `https://push2.eastmoney.com/api/qt/stock/get?secid=${fullCode}&fields=f127,f128,f129,f130,f131,f132,f133,f134,f135,f136,f137,f138,f139,f140,f141,f142,f143,f144,f145,f146,f147,f148,f149,f150`,
        {
          headers: {
            Referer: "https://quote.eastmoney.com",
          },
        },
      );

      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`);
      }

      const data = await response.json();
      console.log("Sector API Response:", data);

      if (!data || !data.data) {
        return { sector: "", industry: "" };
      }

      // 从返回的数据中提取板块和行业信息
      const sector = data.data.f127 || data.data.f129 || data.data.f131 || "";
      const industry = data.data.f128 || data.data.f130 || data.data.f132 || "";

      return { sector, industry };
    } catch (error) {
      console.error("Failed to fetch sector info:", error);
      return { sector: "", industry: "" };
    }
  }

  protected async fetchSecurityInfo(code: string): Promise<SecurityInfo> {
    const { market, pureCode } = this.parseStockCode(code);
    const fullCode = this.getFullCode(market, pureCode);

    try {
      // 首先获取板块和行业信息
      console.log("Fetching sector info for:", code);
      const { sector, industry } = await this.getSectorAndIndustry(code);
      console.log("Got sector info:", { sector, industry });

      // 然后获取其他证券信息
      const response = await fetch(
        `${this.quoteApi}?fields=f57,f58,f43,f169,f170,f46,f44,f45,f168,f47,f60,f59&secid=${fullCode}`,
        {
          headers: {
            Referer: "https://quote.eastmoney.com",
          },
        },
      );

      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`);
      }

      const data = await response.json();
      console.log("Security Info API Response:", data);

      if (!data || !data.data) {
        throw new Error("Invalid response format");
      }

      const quote = data.data;
      const scale = Math.pow(10, Number(quote.f59 ?? 2));

      return {
        code: pureCode,
        name: quote.f58,
        type: this.determineType(code),
        currentPrice: Number(quote.f43) / scale,
        lastUpdate: new Date(),
        market: market as "sh" | "sz" | "bj" | "hk",
        sector,
        industry,
      };
    } catch (error) {
      console.error("Failed to fetch security info:", error);
      throw error;
    }
  }

  protected async fetchPriceData(code: string): Promise<PriceData> {
    const { market, pureCode } = this.parseStockCode(code);
    const fullCode = this.getFullCode(market, pureCode);
    try {
      const url = `${this.quoteApi}?fields=f57,f58,f43,f169,f170,f46,f44,f45,f168,f47,f60,f48,f59&secid=${fullCode}`;

      const response = await fetch(url, {
        headers: {
          Referer: "https://quote.eastmoney.com",
          "User-Agent":
            "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36",
        },
      });

      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`);
      }

      const data = await response.json();
      if (!data || !data.data) {
        console.error("API Response:", data);
        throw new Error("Invalid response format");
      }

      const quote = data.data;
      const scale = Math.pow(10, Number(quote.f59 ?? 2));
      const price = Number(quote.f43) / scale;
      const previousClose = Number(quote.f60) / scale;
      if (!Number.isFinite(price)) throw new Error("行情源未返回有效价格");

      return {
        code: pureCode,
        price,
        change: previousClose ? price - previousClose : 0,
        changePercent: previousClose
          ? ((price - previousClose) / previousClose) * 100
          : 0,
        high: Number(quote.f44) / scale || 0,
        low: Number(quote.f45) / scale || 0,
        open: Number(quote.f46) / scale || 0,
        lastClose: previousClose || 0,
        volume: parseInt(quote.f47) * 100 || 0,
        amount: parseFloat(quote.f48) * 10000 || 0,
        timestamp: new Date(),
      };
    } catch (error) {
      console.error("Failed to fetch price data:", error);
      throw error;
    }
  }

  protected async searchSecurities(query: string): Promise<SearchResult[]> {
    if (!query.trim()) {
      return [];
    }

    try {
      const response = await fetch(
        `${this.searchApi}?cb=jQuery&input=${encodeURIComponent(query)}&token=D43BF40C&type=14`,
        {
          headers: {
            Referer: "https://quote.eastmoney.com",
          },
        },
      );

      if (!response.ok) {
        throw new Error(`HTTP error! status: ${response.status}`);
      }

      const text = await response.text();
      if (!text) {
        return [];
      }

      const jsonStr = text.replace(/^jQuery\((.*)\)$/, "$1");
      const data = JSON.parse(jsonStr);
      console.log("Search API Response:", data);

      if (
        !data ||
        !data.QuotationCodeTable ||
        !Array.isArray(data.QuotationCodeTable.Data)
      ) {
        return [];
      }

      return data.QuotationCodeTable.Data.filter(
        (item: any) => item && item.Code && item.Name,
      )
        .slice(0, 12)
        .map((item: any) => {
          const { market } = this.parseStockCode(item.Code);
          return {
            code: item.Code,
            name: item.Name,
            type: this.determineType(item.Code, item.SecurityTypeName),
            market: market,
            sector: item.SecurityTypeName || "",
            industry: item.Industry || "",
          };
        });
    } catch (error) {
      console.error("Failed to search securities:", error);
      return [];
    }
  }

  private getFullCode(market: string, code: string): string {
    if (market === "sh") return `1.${code}`;
    if (market === "sz") return `0.${code}`;
    if (market === "hk") return `116.${code}`;
    if (market === "bj") return `0.${code}`;
    return code;
  }

  private determineType(code: string, typeHint = ""): SecurityType {
    const normalizedCode = code
      .toUpperCase()
      .replace(/^(SH|SZ|BJ)/, "")
      .replace(/\.(SH|SZ|BJ)$/, "");
    const normalizedHint = typeHint.toUpperCase();

    if (normalizedHint.includes("ETF")) return "etf";
    if (/股票|A股|深A|沪A|主板|创业板|科创板/.test(typeHint)) {
      return "stock";
    }
    if (/LOF|基金/.test(normalizedHint)) return "fund";

    // 黄金代码规则
    if (normalizedCode.startsWith("000307")) {
      return "gold";
    }

    // ETF代码规则
    if (
      normalizedCode.startsWith("51") ||
      normalizedCode.startsWith("56") ||
      normalizedCode.startsWith("588") ||
      normalizedCode.startsWith("159")
    ) {
      return "etf";
    }

    if (normalizedCode.startsWith("11") || normalizedCode.startsWith("12"))
      return "bond";

    // 深市 A 股必须先于基金规则判断，避免 001/002/003 被 00 前缀误伤。
    if (
      /^(000|001|002|003|300|301)\d{3}$/.test(normalizedCode) ||
      /^(600|601|603|605|688|689)\d{3}$/.test(normalizedCode) ||
      /^[489]\d{5}$/.test(normalizedCode)
    ) {
      return "stock";
    }

    // 基金代码规则
    if (
      normalizedCode.startsWith("15") ||
      normalizedCode.startsWith("16") ||
      normalizedCode.startsWith("50") ||
      normalizedCode.startsWith("015")
    ) {
      return "fund";
    }

    // 默认处理为股票
    return "stock";
  }
}
