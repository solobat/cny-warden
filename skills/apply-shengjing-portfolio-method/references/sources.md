# Sources and attribution

Use these sources to verify provenance. Prefer original or direct reposts over commentary. Public pages and availability may change.

Identity was last reviewed on 2026-08-11. The machine-readable registry is [account-registry.json](account-registry.json), and the curated collection seeds are in [source-manifest.json](source-manifest.json). Never resolve identity from the name `盛京剑客` alone.

## Account identity

- **Weibo, confirmed:** `盛京剑客不复盘`, uid `7737396735`. A public post from this uid reproduces a `剑客杂谈` article under the author name `盛京剑客`, providing a cross-platform link.
- **WeChat public account, confirmed identity but dual naming:** stable original id `gh_fcd532200ad0` and article biz id `MzU1NjUwNjM4Ng==`; public indexes use `盛京剑客`, while older article headers and the 2020 identity statement use `剑客杂谈`. The same-account rename is a high-confidence inference because WeChat does not expose a public rename history; use stable ids rather than the display name.
- **Zhihu, historical/deleted:** stable author id `6e73d75a4987902b60d2f30d4da76da6`. Multiple retained answers resolve to this id and the old biography `07年起全职操盘，现为独立投资人`. Search pages often mix several authors under one answer URL, so validate through the public answer API.
- **Snowball, historical/deleted:** uid `6784593966`. The primary profile is now inaccessible, but an automated RSS record, independently reproduced original URLs, and a third-party index all map this uid to `盛京剑客`. Preserve the multi-source nature of this conclusion when citing it.
- **Snowball, explicitly excluded:** uid `9908169081` is a same-name parody/hostile account whose profile and posts ridicule the subject. Never ingest it as first-party content.

## Collection

Run the collector from the repository root:

```bash
python3 skills/apply-shengjing-portfolio-method/scripts/collect_public_corpus.py --metadata-only
```

The collector uses only public pages and public endpoints, does not authenticate or bypass access controls, rate-limits requests, verifies exposed stable author IDs, and writes to ignored `.cache/shengjing-corpus/corpus.jsonl`. A failed or blocked source remains a gap; do not replace it with an unverified same-name result.

## Curated public reproductions

- [2020 account-identity statement](https://tylorliu.github.io/152112606.html) — archived reproduction saying the then-official channels were Snowball `盛京剑客` and public account `剑客杂谈`, with the Zhihu account already abandoned.
- [Weibo/public-account cross-post](https://www.sina.cn/news/detail/4934623911741614.html) — direct platform reproduction connecting Weibo uid `7737396735` with a `剑客杂谈` article authored as `盛京剑客`.
- [盛京剑客系列1：用一个公式彻底讲透股票投资](https://blog.sina.com.cn/s/blog_5fcf39aa0102y4fg.html) — attributed article explaining price as PE × earnings and the interaction between growth and valuation.
- [极简估值教程——价值投资系统建构举隅](https://blog.sina.com.cn/s/blog_5fcf39aa0102ykpr.html) — attributed article with illustrative PEG, expected-return, diversification, buy/sell, replacement, and rebalance rules. It explicitly says parameters are examples that investors may change.
- [再谈不可重仓的逻辑](https://xueqiu.com/5455690254/259896015) — third-party reproduction emphasizing unknowable future information and black-swan risk as the reason not to concentrate or leverage. Uid `5455690254` is not the author's historical uid.

## First-party platform records

- [Zhihu answer 278292975](https://www.zhihu.com/api/v4/answers/278292975?include=author) — retained answer whose author object resolves to the verified historical id. Use the API object, not a search result page, for authorship.
- [Zhihu answer 1812053148](https://www.zhihu.com/api/v4/answers/1812053148?include=author) — independent retained answer resolving to the same historical id.
- [Weibo profile uid 7737396735](https://weibo.com/u/7737396735) — current public profile. Filter for investment-framework material; most current posts are outside the skill's scope.
- [WeChat account index gh_fcd532200ad0](https://mp.data258.com/article/category/gh_fcd532200ad0) — public index exposing the stable original id and current account description. It is an identity/index aid, not a substitute for article text.
- [2022 public-account cross-platform statement](https://mp.weixin.qq.com/s?__biz=MzU1NjUwNjM4Ng==&mid=2247485437&idx=2&sn=84a618acd994ed50f5abb3851d4b42e6&chksm=fbc54b80ccb2c2963d343e209a682fc42f5ee25977d9d7135cdf8e564c20f6b47d523903920b) — first-party identity anchor connecting the public account, Weibo name, and the lost Zhihu channel. Availability may depend on WeChat access controls.
- [Snowball RSS identity record](https://github.com/fa93hws/snowball-rss/issues/88) — independent automated record mapping `盛京剑客` posts to historical uid `6784593966`; combine with the preserved original-status links in the account registry.

## Secondary reproductions

- [对于投资的十反对与十提倡](https://xueqiu.com/8344120571/215842339) — reproduced list covering leverage, concentration, speculation, turnover, emotion, independent thinking, and systematic learning.
- [选公司的要点及低频再平衡](https://xueqiu.com/5448109575/210042101) — secondary reproduction of uniqueness/leadership, pricing/volume growth, shareholder quality, portfolio construction, and thesis-change examples.
- [盛京剑客学习指南升级版](https://xueqiu.com/6666102117/219575194) — secondary index describing long-term investing, portfolio, valuation, company analysis, and buy-plan topics.

## Interpretation limits

- The source corpus includes reposts, deleted originals, and fan-curated collections. Do not claim perfect completeness or current endorsement by the author.
- Search result pages may show another answer's URL while displaying a `盛京剑客` excerpt lower on the page. Only ingest a Zhihu item when its API `author.id` matches the registry.
- A 17173 tag named `剑客杂谈` aggregates gaming/anime content by `血羽剑客`; it is unrelated and illustrates why name matching is unsafe.
- Ignore inflammatory persona, politics, lifestyle commentary, stock touting, and unverifiable performance claims. They are irrelevant to the portfolio workflow.
- Preserve only testable investment principles. Label thresholds introduced by CNY Warden as product adaptations.
- Refresh this reference if newer first-party investment-framework material becomes accessible.
