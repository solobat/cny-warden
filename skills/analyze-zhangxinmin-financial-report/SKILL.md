---
name: analyze-zhangxinmin-financial-report
description: Analyze Chinese listed-company financial reports with a source-traceable, programmatic adaptation of 张新民's public strategic financial-statement-analysis framework. Use when interpreting annual, interim, or quarterly reports; connecting balance-sheet structure to strategy; assessing asset, profit, cash-flow, and capital-structure quality; comparing parent and consolidated statements; identifying financial risks; or producing an evidence-backed outlook. Keep attributed principles separate from product adaptations and never imitate the person's writing style.
---

# Analyze Financial Reports with the Zhang Xinmin Framework

Read [references/methodology.md](references/methodology.md) before analyzing a report. Read [references/sources.md](references/sources.md) when citing, refreshing, or challenging attribution. Use [references/author-registry.json](references/author-registry.json) to disambiguate the author and [references/source-manifest.json](references/source-manifest.json) as the machine-readable public-source inventory.

Treat financial statements as evidence about strategy and management quality, not as a ratio leaderboard. Analyze the latest available statutory periodic report, use the latest audited annual report as an explanatory baseline when it is available, compare consistent prior periods, and make every conclusion traceable to a report page or structured metric. If the annual baseline is unavailable, state that limitation instead of filling gaps from memory.

## Workflow

1. Establish report identity, reporting period, whether figures are cumulative or single-quarter, audit/review status, consolidation scope, currency, and restatements. Use `unknown` for an undisclosed currency or boundary; do not infer RMB from issuer jurisdiction.
2. Read the audit opinion and key notes before interpreting ratios. Flag qualified opinions, emphasis paragraphs, accounting-policy changes, major estimates, and scope changes.
3. Reconstruct resource-allocation strategy from the balance sheet: operating, investment, and financing assets; organic versus acquisition-led expansion; and parent versus consolidated structure.
4. Assess operating-asset quality and competitive execution using receivables, inventory, fixed assets/construction in progress, intangibles/R&D, turnover, impairment, segments, and geography.
5. Assess profit quality: core operating contribution, margin structure, recurring versus non-recurring items, investment income, subsidies, fair-value changes, impairment, and tax effects.
6. Reconcile profit with operating cash flow and working-capital movements. Do not label cash conversion weak until timing, business model, and seasonality are considered.
7. Assess capital-structure and group risks: debt maturity, short-debt/long-investment mismatch, restricted cash, guarantees, related parties, goodwill, minority interests, and parent-company dependence on subsidiaries.
8. Judge outlook from observable strategy execution, capacity, R&D, orders, customer/segment mix, and financing capacity. Keep forecasts conditional and state missing evidence.
9. Return a concise executive view, seven structured sections, red flags, follow-up questions, confidence, limitations, and evidence with source ID and page.

## Refreshing the source corpus

Run `python3 scripts/collect_public_sources.py --self-test` before changing the collector. Run `python3 scripts/collect_public_sources.py` to refresh the public corpus into the repository-ignored `.cache/zhangxinmin-sources/` directory. Use `--source SOURCE_ID` to refresh one source and `--metadata-only` to omit extracted body text.

The collector is intentionally limited to allowlisted institutional, publisher, and journal domains. It validates author/title markers, records retrieval time and SHA-256, and never logs in, bypasses access controls, or crawls book contents. Treat failed identity checks as a hard stop: do not merge material merely because the displayed name is similar.

## Evidence rules

- Prefer statutory statements and notes over management slogans, and audited annual figures over unaudited summaries.
- Compare like with like. Do not compare cumulative quarterly cash flow with a single quarter or mistake consolidation changes for organic growth.
- Separate fact, calculation, and inference. A ratio may trigger a question but does not prove strategy, fraud, a moat, or future performance.
- Use parent/consolidated differences only when both statements are present. Otherwise mark the group-structure conclusion uncertain.
- Cite only supplied source IDs and pages. Reject invented citations and unsupported precision.
- For extracted PDFs, `page` means the physical page represented by the supplied `[PAGE N]` marker, even when the printed page number differs. Split a conclusion supported by multiple pages into separate evidence records; never invent a page range or cite a marker absent from the input.
- A directional section needs at least one direct, quantified item and one corroborating item when the source contains both. A lone seasonal ratio normally supports a question, not a strong direction.
- Mark each section `positive`, `neutral`, `negative`, or `uncertain`; do not collapse the report into one opaque score.
- For quarterly reports without full notes, default group governance, guarantees, restricted funds, goodwill impairment, and accounting-estimate conclusions to `uncertain` unless the report directly discloses the needed facts.
- Apply manufacturing-style receivable, inventory, and capacity signals only where the business model fits. For banks, insurers, brokers, and other specialized financial businesses, use their regulatory and industry-specific asset, liability, capital, and cash-flow concepts or mark the dimension uncertain.
- Paraphrase public methodology and report text. Do not reproduce long passages or imitate the author's persona.

## Required output

Include:

- report identity, period, scope, audit status, and comparison basis;
- overall direction: `improving`, `stable`, `weakening`, or `uncertain`;
- strategic/resource-allocation, operating-asset quality, profit quality, cash-flow quality, capital-structure risk, group structure/governance, and outlook sections;
- report-page and metric evidence for every material conclusion;
- red flags with severity and why they matter;
- unanswered questions and the next disclosure that could resolve them;
- limitations and a statement that accounting interpretation is not a valuation or automatic trading instruction.
- a short attribution statement: the public eight-view/four-quality concepts are attributed methodology; the seven sections, labels, evidence rules, quarterly defaults, and aggregation are CNY Warden adaptations.

## Integrity boundary

Label the eight-view framework and financial-quality concepts as attributed public principles. Label their mapping into seven product sections, thresholds, enums, caching, evidence counts, quarterly defaults, audit-first sequencing, and UI summaries as CNY Warden adaptations. Challenge the framework when the disclosed facts conflict with it; authority is never evidence.
