import React, { useRef, useState } from "react";
import { useInvestmentStore } from "../../store";
import { SearchResult, SecurityType } from "../../services/types";
import { SecuritySearch } from "./SecuritySearch";

const inferType = (code: string): SecurityType => {
  if (code.toUpperCase() === "CASH") return "cash";
  if (/^(51|56|58|15)/.test(code)) return "etf";
  if (/^(11|12)/.test(code)) return "bond";
  if (/^(16|50)/.test(code)) return "fund";
  return "stock";
};

export const QuickEntry: React.FC = () => {
  const { addInvestment, addInvestments, investments } = useInvestmentStore();
  const [selected, setSelected] = useState<SearchResult | null>(null);
  const [amount, setAmount] = useState("");
  const [averageCost, setAverageCost] = useState("");
  const [target, setTarget] = useState("");
  const [bulkText, setBulkText] = useState("");
  const [message, setMessage] = useState<string | null>(null);
  const amountRef = useRef<HTMLInputElement>(null);

  const chooseSecurity = (security: SearchResult) => {
    setSelected(security);
    setMessage(null);
    requestAnimationFrame(() => amountRef.current?.focus());
  };

  const commit = () => {
    if (!selected) {
      setMessage("先搜索并选择一个标的。");
      return;
    }
    const parsedAmount = Number(amount);
    if (!Number.isFinite(parsedAmount) || parsedAmount < 0) {
      setMessage("份额需要是大于或等于 0 的数字。");
      return;
    }
    addInvestment({
      code: selected.code,
      name: selected.name,
      type: selected.type,
      amount: parsedAmount,
      averageCost: averageCost ? Number(averageCost) : undefined,
      targetPercentage: target ? Number(target) : 0,
      currentPrice: selected.type === "cash" ? 1 : undefined,
      lastUpdate: new Date(),
      sector: selected.sector,
      industry: selected.industry,
    });
    setSelected(null);
    setAmount("");
    setAverageCost("");
    setTarget("");
    setMessage(`已加入 ${selected.name}，行情将在下一轮刷新。`);
  };

  const addCash = () =>
    chooseSecurity({
      code: "CASH",
      name: "现金",
      type: "cash",
      market: "cash",
      sector: "现金",
      industry: "现金",
    });

  const importLines = () => {
    const existingCodes = new Set(
      investments.map((investment) => investment.code.toUpperCase()),
    );
    const additions: Parameters<typeof addInvestments>[0] = [];
    let skipped = 0;
    bulkText
      .split(/\r?\n/)
      .filter(Boolean)
      .forEach((line) => {
        const [rawCode, rawName, rawAmount, rawCost, rawTarget] = line
          .split(/[\t,，]/)
          .map((part) => part.trim());
        const code = rawCode?.toUpperCase();
        const parsedAmount = Number(rawAmount);
        if (
          !code ||
          existingCodes.has(code) ||
          !Number.isFinite(parsedAmount)
        ) {
          skipped += 1;
          return;
        }
        const type = inferType(code);
        additions.push({
          code,
          name: rawName || code,
          type,
          amount: parsedAmount,
          averageCost: rawCost ? Number(rawCost) : undefined,
          targetPercentage: rawTarget ? Number(rawTarget) : 0,
          currentPrice: type === "cash" ? 1 : undefined,
          lastUpdate: new Date(),
        });
        existingCodes.add(code);
      });
    addInvestments(additions);
    setBulkText("");
    setMessage(
      `批量加入 ${additions.length} 项${skipped ? `，跳过 ${skipped} 行` : ""}。`,
    );
  };

  return (
    <section
      id="quick-entry"
      className="quick-entry"
      aria-labelledby="quick-entry-title"
    >
      <div className="section-kicker">QUICK LEDGER</div>
      <div className="section-heading-row">
        <h2 id="quick-entry-title">快速录入</h2>
        <button type="button" className="text-button" onClick={addCash}>
          录入现金
        </button>
      </div>
      <div className="entry-grid">
        <SecuritySearch onSelect={chooseSecurity} />
        <label>
          份额
          <input
            ref={amountRef}
            type="number"
            min="0"
            step="any"
            value={amount}
            onChange={(event) => setAmount(event.target.value)}
            placeholder="100"
          />
        </label>
        <label>
          成本价
          <input
            type="number"
            min="0"
            step="any"
            value={averageCost}
            onChange={(event) => setAverageCost(event.target.value)}
            placeholder="可选"
          />
        </label>
        <label>
          目标 %
          <input
            type="number"
            min="0"
            max="100"
            step="0.1"
            value={target}
            onChange={(event) => setTarget(event.target.value)}
            placeholder="0"
            onKeyDown={(event) => event.key === "Enter" && commit()}
          />
        </label>
        <button
          type="button"
          className="primary-action"
          onClick={commit}
          disabled={!selected}
        >
          {selected ? `加入 ${selected.name}` : "选择标的"}
        </button>
      </div>
      {selected && (
        <p className="selection-note">
          已选：{selected.name} · {selected.code}。填完目标占比后按 Enter
          即可加入。
        </p>
      )}
      {message && (
        <p className="entry-message" role="status">
          {message}
        </p>
      )}

      <details className="bulk-entry">
        <summary>批量粘贴持仓</summary>
        <div className="bulk-entry-body">
          <p>每行：代码，名称，份额，成本价，目标占比。支持逗号或制表符。</p>
          <textarea
            value={bulkText}
            onChange={(event) => setBulkText(event.target.value)}
            rows={4}
            placeholder={
              "600519,贵州茅台,100,1420,12\n510300,沪深300ETF,3000,3.85,20"
            }
          />
          <button
            type="button"
            className="secondary-action"
            onClick={importLines}
            disabled={!bulkText.trim()}
          >
            导入这些持仓
          </button>
        </div>
      </details>
    </section>
  );
};
