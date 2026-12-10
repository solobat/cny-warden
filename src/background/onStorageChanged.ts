import { Investment } from "../store/index";

// 监听投资数据变化
chrome.storage.onChanged.addListener((changes, namespace) => {
  if (namespace === "local" && changes.investments) {
    const newInvestments: Investment[] = changes.investments.newValue || [];
    void checkAndNotifyRebalance(newInvestments);
  }
});

function checkRebalanceNeeded(investments: Investment[], threshold: number) {
  if (!investments.length) return null;

  const now = Date.now();
  if (
    investments.some((inv) => {
      if (!Number.isFinite(inv.amount) || inv.amount < 0) return true;
      if (inv.type === "cash" || inv.amount === 0) return false;
      const updatedAt = inv.lastUpdate
        ? new Date(inv.lastUpdate).getTime()
        : NaN;
      return (
        !Number.isFinite(inv.currentPrice) ||
        (inv.currentPrice ?? 0) <= 0 ||
        inv.priceStale ||
        !Number.isFinite(updatedAt) ||
        now - updatedAt > 72 * 60 * 60 * 1000 ||
        updatedAt > now + 5 * 60 * 1000
      );
    })
  )
    return null;

  const totalAmount = investments.reduce((sum, inv) => {
    const price = inv.type === "cash" ? 1 : inv.currentPrice || 0;
    return sum + price * inv.amount;
  }, 0);
  if (totalAmount <= 0) return null;
  const needsRebalance = investments.filter((inv) => {
    if (!Number.isFinite(inv.targetPercentage) || inv.targetPercentage <= 0)
      return false;
    const price = inv.type === "cash" ? 1 : inv.currentPrice || 0;
    const actualPercentage = ((price * inv.amount) / totalAmount) * 100;
    const deviation = Math.abs(actualPercentage - inv.targetPercentage);
    return deviation > threshold;
  });

  return needsRebalance.length > 0 ? needsRebalance : null;
}

async function checkAndNotifyRebalance(investments: Investment[]) {
  const settings = await chrome.storage.local.get([
    "notificationsEnabled",
    "rebalanceAlertThreshold",
  ]);
  if (settings.notificationsEnabled === false) return;
  const threshold =
    Number.isFinite(settings.rebalanceAlertThreshold) &&
    settings.rebalanceAlertThreshold > 0
      ? settings.rebalanceAlertThreshold
      : 5;
  const needsRebalance = checkRebalanceNeeded(investments, threshold);
  if (needsRebalance) await notifyRebalance(needsRebalance, threshold);
}

async function notifyRebalance(investments: Investment[], threshold: number) {
  const { lastRebalanceNoticeAt = 0 } = await chrome.storage.local.get([
    "lastRebalanceNoticeAt",
  ]);
  if (Date.now() - lastRebalanceNoticeAt < 6 * 60 * 60 * 1000) return;
  await chrome.notifications.create({
    type: "basic",
    iconUrl: "img/icon-128.png",
    title: "投资组合仓位偏离待复核",
    message:
      investments.length +
      " 个投资项的实际比例与目标比例偏差超过 " +
      threshold +
      " 个百分点。请结合最新现金、估值与质地复核；偏离不代表需要立即买卖。",
    priority: 2,
  });
  await chrome.storage.local.set({ lastRebalanceNoticeAt: Date.now() });
}
