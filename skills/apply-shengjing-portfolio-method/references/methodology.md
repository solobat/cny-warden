# Methodology

## 1. Attributed core

The public material consistently emphasizes:

- Do not borrow or use leverage for stock investing.
- Avoid a single-stock bet; use a diversified portfolio because future information is unknowable.
- Treat stocks as business ownership, not short-term chips.
- Prefer long holding periods and low turnover.
- Judge with macro context, industry, company quality, and valuation rather than recent price direction or emotion.
- Require a decision system to expose its logic, assumptions, and scope of application; do not mechanically copy a rule or indicator whose causal argument is missing.
- Use probability and portfolio outcomes; do not require every holding to outperform.
- Rebalance infrequently by trimming positions whose capital share grew and adding to smaller qualified positions.
- Exit when the business thesis changes; do not confuse a falling price with thesis failure.

Do not distill persona, market prophecy, self-reported performance, topical stock calls, or rhetorical certainty into decision rules. A recurring claim is not automatically a sound principle; retain only claims that can be converted into testable inputs and challenged by current evidence.

One published system example uses 20 positions, 10 industries, no more than five positions in one industry, and semiannual or annual rebalancing. Its numerical parameters are explicitly presented as adjustable examples, not universal constants.

## 2. Business-quality gate

Assess three dimensions before treating low valuation as investable:

1. **Competitive position:** uniqueness, leadership, or another durable reason competitors cannot easily erase returns.
2. **Growth engine:** credible pricing power and/or volume growth. Separate past growth from forward evidence.
3. **Controlling-shareholder quality:** aligned capital allocation, credible governance, and no material behavior that weakens minority-holder interests.

Mark the thesis:

- `supported`: at least two independent current facts support each required dimension;
- `uncertain`: evidence is missing, stale, contradictory, or only narrative;
- `broken`: a core dimension materially deteriorated and the change appears durable.

Automated financial metrics can screen, but cannot establish monopoly or governance quality. Require manual evidence before a strong add recommendation.

## 3. Valuation gate

Use the following in descending reliability:

1. Current PE/PB versus the company's own long history.
2. Forward earnings growth from multiple dated sources.
3. PEG and expected-return models only when the forward estimate is credible.

The referenced example uses:

`PEG = PE / (growth_rate × 100)`

`expected_annual_return = (terminal_PE / current_PE)^(1 / years) × (1 + growth_rate) - 1`

Example parameters include PEG below 1.2, growth above 10%, expected annual return above 35%, and current PE no higher than its historical mean. Treat all four as illustrative. Cap implausibly high growth assumptions, test downside cases, and show sensitivity.

Do not calculate the expected-return formula from trailing growth alone. If forward growth is unavailable, use historical valuation percentile as a weaker screen and downgrade confidence.

## 4. Product adaptation for CNY Warden

These are explicit software defaults, not attributed quotations:

- Soft single-stock concentration: greater of target plus its tolerance band, or 8%.
- Hard single-stock concentration: greater of twice target or 10%.
- Industry soft limit: 20%; hard limit: 25%. This approximates the example portfolio's diversification intent.
- Scheduled rebalance review: every 6–12 months. The engine may monitor continuously but should suppress low-priority turnover between reviews.
- Position tolerance: greater of 1 percentage point or 35% of target weight, capped at 3 percentage points.
- Prefer new cash to fill qualified underweights before selling acceptable businesses.
- If cash has no target, treat it as an unallocated buffer rather than forcing deployment. State the missing cash policy.
- Reconcile listed holdings with supplied industry totals. If they do not tie, preserve the supplied totals for risk checks but report the unexplained remainder.

## 5. Action rules

### Exit

Use only when the thesis is `broken`, or when credible forward analysis implies no return margin and the evidence is strong. Do not exit from price decline alone.

### Rebalance reduce

Use when:

- a hard concentration limit is breached; or
- valuation is high, position is overweight, and quality does not justify the risk; or
- selling is needed during a scheduled rebalance to fund stronger qualified underweights.

When giving a reference adjustment, distinguish the minimum reduction needed to clear a hard safety limit from the larger amount needed to return to target. Label both when they differ; do not imply either amount is an executable order.

### Pause additions

Use when quality is acceptable but position is already above target, valuation is high, or industry concentration blocks additional exposure.

### Add in batches

Require all of:

- thesis `supported`;
- valuation margin present;
- position below its tolerance band;
- post-add single-stock and industry exposure within limits;
- no leverage or short-term cash need.

### Research candidate

Use instead of add when allocation and valuation pass but business-quality evidence is incomplete.

### Hold

Use when thesis remains intact and no higher-priority rule fires.

## 6. Confidence

- `high`: fresh price, sufficient valuation history, current fundamental evidence, and no major conflict.
- `medium`: position and valuation data are sound but a qualitative gate is incomplete.
- `low`: stale price, thin history, missing targets, missing fundamental evidence, or contradictory sources.

Never hide evidence gaps behind a numeric score.
