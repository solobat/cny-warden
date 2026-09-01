import { SecurityType } from "../services/types";

export interface Investment {
  id: string;
  code: string;
  name: string;
  type: SecurityType;
  amount: number;
  averageCost?: number;
  targetPercentage: number;
  currentPrice?: number;
  priceChange?: number;
  priceChangePercent?: number;
  dayHigh?: number;
  dayLow?: number;
  priceKind?: "trade" | "nav" | "fixed";
  priceSource?: string;
  priceStale?: boolean;
  priceStaleReason?: string;
  lastUpdate?: Date;
  sector?: string; // 所属板块
  industry?: string; // 所属行业
}

export interface PortfolioSnapshot {
  timestamp: Date;
  totalValue: number;
  dayChange: number;
}
