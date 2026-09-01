import type { CompanyAnnouncement } from "./tushare";

interface EastmoneyAnnouncement {
  art_code?: string;
  title?: string;
  title_ch?: string;
  notice_date?: string;
  columns?: Array<{ column_name?: string }>;
  codes?: Array<{ stock_code?: string }>;
}

interface EastmoneyAnnouncementResponse {
  success?: number;
  message?: string;
  data?: { list?: EastmoneyAnnouncement[] };
}

const normalizeStockCode = (code: string) =>
  code
    .toUpperCase()
    .replace(/^(SH|SZ|BJ)/, "")
    .replace(/\.(SH|SZ|BJ)$/, "");

const compactDate = (date: string) => date.slice(0, 10).replace(/-/g, "");

export class FreeAnnouncementService {
  async getCompanyAnnouncements(
    code: string,
    limit = 20,
  ): Promise<CompanyAnnouncement[]> {
    const stockCode = normalizeStockCode(code);
    if (!/^\d{6}$/.test(stockCode)) {
      throw new Error("免费公告源当前仅支持 A 股六位代码");
    }

    const params = new URLSearchParams({
      sr: "-1",
      page_size: String(Math.max(1, Math.min(limit, 50))),
      page_index: "1",
      ann_type: "A",
      client_source: "web",
      stock_list: stockCode,
    });
    const response = await fetch(
      `https://np-anotice-stock.eastmoney.com/api/security/ann?${params}`,
    );
    if (!response.ok) {
      throw new Error(`东方财富公告请求失败（${response.status}）`);
    }

    const payload = (await response.json()) as EastmoneyAnnouncementResponse;
    if (payload.success !== 1) {
      throw new Error(payload.message || "东方财富公告暂不可用");
    }

    return (payload.data?.list || [])
      .filter((item) => item.art_code && item.notice_date)
      .map((item) => ({
        date: compactDate(item.notice_date || ""),
        title: item.title_ch || item.title || "未命名公告",
        url: `https://data.eastmoney.com/notices/detail/${stockCode}/${item.art_code}.html`,
        category: item.columns?.[0]?.column_name,
        source: "东方财富",
      }));
  }
}
