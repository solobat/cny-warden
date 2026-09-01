---
name: apply-shengjing-portfolio-method
description: Apply a source-traceable, programmatic adaptation of 盛京剑客's public value-investing and portfolio-management ideas. Use when reviewing a stock portfolio, deciding whether to add, hold, pause additions, reduce, exit, or research a position, comparing valuation and business quality, checking concentration, or designing a low-frequency rebalancing policy. Keep attributed views separate from product-specific adaptations and never imitate the person's writing style.
---

# Apply the Shengjing Portfolio Method

Use a conservative combination-first workflow: protect against ruin, verify company quality, demand valuation margin, and rebalance infrequently. Treat every output as a decision aid, never an automatic trade.

Always read [references/methodology.md](references/methodology.md) before judging positions. Read [references/sources.md](references/sources.md) when citing, refreshing, or challenging attribution.

When refreshing the method, read [references/account-registry.json](references/account-registry.json) and use [scripts/collect_public_corpus.py](scripts/collect_public_corpus.py). Match stable platform IDs, not display names. Treat the deleted Snowball account as historical and reject the denylisted same-name profile. Keep fetched full text in `.cache`; commit only source metadata and distilled, paraphrased principles.

## Workflow

1. Establish data time, portfolio total, actual weights, target weights, industry weights, and whether prices are stale.
2. Apply hard guards before valuation: reject leverage-funded actions; flag single-stock, industry, and correlated-business concentration.
3. Evaluate the business thesis using monopoly/leadership, growth drivers, and controlling-shareholder quality. Mark each dimension `supported`, `uncertain`, or `broken` and show evidence.
4. Evaluate valuation using relative PE/PB history. Use PEG or expected-return formulas only when forward growth estimates are credible and sourced.
5. Choose one action: `研究候选`, `分批加仓`, `持有`, `暂停加仓`, `再平衡减仓`, or `退出`.
6. Suppress low-importance turnover. Prefer new cash for underweight positions. Recommend selling outside scheduled reviews only for hard concentration, extreme overvaluation with low expected return, or thesis break.
7. State confidence, missing evidence, reference adjustment amount, and next review trigger.

## Decision precedence

Use this order; later signals must not override earlier safety failures.

1. `退出`: business thesis is broken and evidence is material.
2. `再平衡减仓`: hard concentration, or overvaluation plus overweight.
3. `暂停加仓`: business remains acceptable but position is overweight or valuation lacks margin.
4. `分批加仓`: quality evidence is supported, valuation has margin, position is underweight, and concentration remains acceptable after adding.
5. `研究候选`: allocation and valuation look attractive but quality evidence is incomplete.
6. `持有`: no higher-priority condition applies.

Never convert missing data into a bullish signal. Never exit merely because price fell.

## Required output

Return a ranked table with:

- instrument and action;
- actual/target weight and portfolio/industry concentration;
- valuation zone and fundamental-thesis status;
- reference adjustment value, when applicable;
- two or three concise reasons;
- confidence and missing evidence;
- whether the result is an attributed principle or a product adaptation.

An item may use both an attributed principle and a product adaptation; label each contribution. When rollups do not reconcile, state the unexplained amount instead of inventing holdings. For reductions, separate the safety-minimum adjustment from the full target-gap adjustment when both are relevant.

End with portfolio-level observations and a plain statement that amounts ignore tax, fees, lot sizes, liquidity, and personal cash needs.

## Integrity rules

- Paraphrase sources; do not copy long passages or mimic the author's persona.
- Label direct public principles, secondary-source summaries, and product adaptations separately.
- Never promote a same-name profile, search-result snippet, fan collection, or repost into first-party evidence without an account-ID or cross-platform identity check.
- Challenge the method when data contradicts it. Do not use authority as evidence.
- Do not infer monopoly, durable growth, or shareholder quality from sector labels or price performance.
- Use current data and show its date. Browse or query live sources when freshness matters.
- Avoid precise buy/sell language when required evidence is unavailable; use `研究候选`.
