import { Investment } from "../store";
import { useConfigStore } from "../store/configStore";

export interface PriceChangeNotification {
  investment: Investment;
  oldPrice: number;
  newPrice: number;
  changePercent: number;
}

export class NotificationService {
  private static instance: NotificationService;
  private constructor() {}

  static getInstance(): NotificationService {
    if (!NotificationService.instance) {
      NotificationService.instance = new NotificationService();
    }
    return NotificationService.instance;
  }

  async sendPriceChangeNotification(notification: PriceChangeNotification) {
    const { investment, oldPrice, newPrice, changePercent } = notification;
    const config = useConfigStore.getState();

    if (
      !config.notificationsEnabled ||
      Math.abs(changePercent) < config.priceAlertThreshold
    ) {
      return;
    }

    const throttleKey = `priceNotice:${investment.id}`;
    const lastNotice =
      (await chrome.storage.local.get([throttleKey]))[throttleKey] || 0;
    if (
      Date.now() - lastNotice <
      config.notificationCooldownMinutes * 60 * 1000
    )
      return;

    // 创建通知
    const title = `${investment.name} (${investment.code})`;
    const message = this.formatMessage(oldPrice, newPrice, changePercent);

    try {
      await chrome.notifications.create({
        type: "basic",
        iconUrl: "img/icon-128.png",
        title,
        message,
        priority: 2,
      });
      await chrome.storage.local.set({ [throttleKey]: Date.now() });
    } catch (error) {
      console.error("Failed to send notification:", error);
    }
  }

  private formatMessage(
    oldPrice: number,
    newPrice: number,
    changePercent: number,
  ): string {
    const direction = changePercent > 0 ? "上涨" : "下跌";
    const change = Math.abs(changePercent).toFixed(2);
    const oldPriceStr = oldPrice.toFixed(2);
    const newPriceStr = newPrice.toFixed(2);

    return `${direction}${change}%\n${oldPriceStr} → ${newPriceStr}`;
  }
}
