# Methodology

## 1. Attributed public framework

Public university and publisher materials describe a strategic financial-statement framework that moves beyond isolated ratios. Using the 2015 UIBE account as the version baseline, the eight labels are: **战略分析、竞争力分析、效益与质量分析、成本分析、项目质量分析、风险分析、价值分析、前景分析**. Preserve the source year when attributing these labels. Later institutional summaries and books vary in wording—for example, some combine operating-asset management with competitiveness or use 财务状况质量分析—so do not claim that one wording is invariant across every version.

The public framework also treats the balance sheet as evidence of resource-allocation and financing choices, while the income statement and cash-flow statement help test how that strategy was executed. Public summaries do not fully define every eight-view term. In particular, do not invent a narrow definition of “项目质量分析” from the label alone.

The public materials also emphasize:

- connect accounting information to business, organization, management, and strategy;
- compare parent-company and consolidated statements to understand group expansion and control;
- evaluate financial-condition quality through asset, capital-structure, profit, and cash-flow quality;
- interpret resource, business, profit, cash-flow, and capital structures together when diagnosing risk;
- avoid stopping at traditional ratio calculation.

Keep attribution strength explicit:

- **direct public support**: the exact eight-view labels, the four-quality framework, strategic reading of asset structure, parent/consolidated comparison, and linking reports to business and strategy;
- **supported extension**: applying those ideas to specific disclosed line items and note reconciliations;
- **CNY Warden adaptation**: audit-first sequencing, quarterly uncertainty defaults, evidence-count rules, enums, risk severity, JSON shape, and deterministic aggregation.

## 2. Reading sequence

### Report boundary

Record period, cumulative/single-period basis, consolidation scope, restatements, currency, audit status, and accounting-policy changes. A changed scope or accounting basis can dominate apparent growth.

### Strategy and resource allocation

Classify resources by economic role rather than only liquidity:

- operating resources: receivables, inventory, production/service assets, operating intangibles;
- investment resources: equity investments, financial assets, investment property, goodwill;
- financing/liquidity resources: cash and financing-related assets.

Infer whether expansion is organic, acquisition-led, financialized, or mixed. Compare parent and group statements before inferring where operations, debt, and cash actually sit.

### Operating-asset quality and competitive execution

Inspect receivables versus revenue, inventory versus sales, productive assets and utilization, R&D/intangibles, impairment, segments, geography, customer concentration, and pricing where disclosed. High balances are not automatically poor quality; judge realizability, profitability, strategic fit, and risk together.

Match the test to the asset's economic substance and value-realization model. The 2025 public article on data resources is a useful contemporary example: inventory-like data resources, intangible-like data resources, and strategically enabling data resources cannot all be assessed by one turnover ratio. This is a business-model principle, not permission to assume unrecognized data has a reliable monetary value.

### Profit quality and cost mechanism

Separate sustainable operating profit from investment income, fair-value changes, subsidies, asset disposals, reversals, and other non-recurring items. Examine gross margin, selling/administrative/R&D/finance costs, operating leverage, tax, and minority interests. Reconcile structural changes with the stated strategy.

### Cash-flow quality

Reconcile net profit to operating cash flow through receivables, inventory, payables, advances/contract liabilities, taxes, and non-cash charges. Prefer consolidated net profit when comparing with consolidated operating cash flow. If only net profit attributable to parent shareholders is supplied, label the comparison approximate because minority interests can break exact compatibility. Use multiple comparable periods and business-model context. Persistent profit without cash or unexplained working-capital absorption deserves investigation, not an automatic fraud label.

### Capital-structure and financial risk

Inspect debt maturity, interest burden, restricted cash, short-debt/long-investment mismatch, refinancing reliance, guarantees, pledges, covenants, related parties, goodwill, impairment exposure, and contingent obligations. Evaluate whether asset structure, cash-generation capacity, and liability maturity match.

### Group structure and governance

When both statement sets exist, compare where cash, debt, profit, investments, dividends, and related-party balances sit. Look for parent dependence on subsidiary dividends, group cash that is not freely available to the parent, and expansion achieved through complex controlled entities.

### Outlook

Use disclosed capacity, capex, construction progress, R&D pipeline, orders, customer/segment changes, pricing, cost changes, and financing capacity. Distinguish observed momentum from management targets and analyst inference. Make conditional scenarios rather than point forecasts when evidence is thin.

## 3. CNY Warden adaptation

The product uses seven report sections rather than forcing an opaque total score: strategy and resource allocation, operating-asset quality, profit quality, cash-flow quality, capital-structure risk, group structure and governance, and outlook.

This seven-section product schema is a presentation mapping of the public eight-view framework, not a claim that the original framework has seven views. Use this explicit crosswalk:

| Public eight-view label | Primary product destination | Boundary |
| --- | --- | --- |
| 战略分析 | strategy_resource_allocation | Infer only from disclosed structure and execution evidence. |
| 竞争力分析 | operating_asset_quality; profit_quality | High margin alone is insufficient. |
| 效益与质量分析 | operating_asset_quality; profit_quality; cash_flow_quality | Keep scale, return, sustainability, and cash realization distinct. |
| 成本分析 | profit_quality | Include cost structure only where comparable disclosure exists. |
| 项目质量分析 | cross-cutting | Preserve the original label; public summaries do not justify a narrower universal definition. |
| 风险分析 | capital_structure_risk; group_structure_governance | Include asset-liability matching and group constraints, not leverage alone. |
| 价值分析 | executive synthesis only | This skill does not produce intrinsic value or a trading signal. |
| 前景分析 | outlook | Use conditional scenarios, not unsupported point forecasts. |

Each section is `positive`, `neutral`, `negative`, or `uncertain`. Overall direction is `improving`, `stable`, `weakening`, or `uncertain`. These enums, evidence-validation rules, cache policy, and UI labels are software adaptations, not attributed quotations or universal thresholds.

Use these deterministic product rules to reduce model drift:

- `positive` or `negative`: direct evidence shows a material favorable or unfavorable direction and, where available, a second compatible fact corroborates it;
- `neutral`: direct evidence is sufficient but material favorable and unfavorable signals balance, or the structure is broadly unchanged;
- `uncertain`: evidence, scope, notes, or comparable periods are insufficient. Missing evidence is not neutral;
- `improving`: at least two core quality sections among operating assets, profit, cash flow, and capital structure are positive with no contradicting high-severity flag;
- `weakening`: at least two core quality sections are negative and each has a direct quantified adverse fact plus an independent corroborating item, or one core negative is corroborated by a high-severity flag built from independent direct evidence;
- `uncertain`: four or more sections are uncertain, the report boundary cannot be established, or conclusions depend on missing scope information;
- otherwise use `stable`, while describing mixed signals in the executive summary.

Confidence is `high` only when an audited full report, relevant notes, compatible comparisons, and page-level evidence support the material conclusions. An unaudited quarterly report is at most `medium`; use `low` when its missing notes materially constrain the conclusion.

Risk severity is also a product convention: `high` threatens earnings sustainability, cash recovery, solvency, control, or asset realizability and is directly evidenced; `medium` is material enough to track at the next disclosure; `low` is a secondary signal. Do not assign `high` from a single seasonal movement without corroboration.

The audit-opinion-first order, non-recurring-item checklist, physical-page citation rule, special handling of incomplete quarterly notes, and specialized-financial-sector fallback are reliability controls added by CNY Warden. They are compatible with the framework but should not be quoted as Zhang Xinmin's rules unless a direct source is added.

## 4. Guardrails

- Do not infer fraud from one anomaly.
- Do not infer competitive advantage from high margin alone.
- Do not infer cash-flow deterioration from one seasonal period.
- Do not treat accounting profit as valuation.
- Do not compare incompatible periods or scopes.
- Do not use unaudited quarterly reports to make strong conclusions about notes they do not disclose.
- Treat a single-quarter receivable, inventory, or cash-conversion movement as a question unless another comparable period, direct explanation, or full note corroborates it.
- For quarterly reports without relevant notes, default governance, guarantees, restricted cash, goodwill impairment, and major-estimate judgments to uncertain.
- Use physical extraction markers such as `[PAGE 6]` for citations; do not substitute printed page labels.
- Split cross-page support into multiple evidence records with one existing physical page marker each; never emit a synthetic page range.
- Use `unknown` when currency, scope, audit status, or period basis is not disclosed; do not fill it from jurisdiction or convention.
- In outlook, explicitly contrast management claims with observable report evidence and do not count an unsupported slogan as corroboration.
- Do not reuse manufacturing indicators mechanically for banks, insurers, brokers, or other specialized financial businesses.
- State what the report cannot establish.
