# CNY Warden local API

轻量的单机 Go sidecar。它只监听 `127.0.0.1`，保存组合主账本，并把外部数据请求、缓存和历史记录从 Chrome 扩展中分离出来。

## 数据源

- 股票、ETF 行情：东方财富批量行情，失败时自动切换新浪批量行情
- 场外基金：天天基金历史净值接口（使用最近公布的单位净值）
- 公司公告：东方财富免费公告接口
- 法定定期报告：巨潮资讯官方披露目录与 PDF 原文
- 估值与财务指标：Tushare Pro `daily_basic`、`fina_indicator`
- 股票行业与地域板块：Tushare Pro `stock_basic`，全市场缓存 7 天
- 股票相对估值：Tushare Pro `daily_basic` 近三年 PE/PB 历史分位，单标的缓存 6 小时
- AI 基本面复核：DeepSeek OpenAI 兼容接口；发送结构化持仓、多期指标、公告线索和重点年报摘录，结果在本机缓存并每日复核
- 最近一期财报解读：按张新民公开的战略与财务质量框架，对最新非摘要定期报告生成七维、带页码的结构化报告；同一报告只分析一次
- 市场股票池：Tushare `stock_basic`、`trade_cal`、`daily_basic` 与 `daily`；只保留 SSE/SZSE、总市值至少 100 亿元且名称不含 ST/PT 的正常上市股票，并依据 `act_name` / `act_ent_type` 标记中央、地方及其他国资背景
- 盛京市场初筛：`shengjingStatus` 保留严格的多源质地证据状态；`shengjingStage` 将批量筛选结果区分为研究候选、继续核验、风险复核、逻辑疑似破坏和数据不足，避免把“尚未完成完整验证”误显示成没有筛选结论
- 全市场质地初筛：以最多 50 只为一批，把盛京剑客质地门槛与张新民财务质量框架组合为低成本 DeepSeek 结构化筛选
- 近期环境证据：东方财富批量公告与市场快讯、Tushare 沪深300指数日线、市场宽度与 SHIBOR；公告按批次缓存 12 小时，财务指标缓存 21 天

## 使用 PM2 运行

```bash
cp server/.env.example server/.env
# 编辑 server/.env，按需填写 TUSHARE_TOKEN、DEEPSEEK_API_KEY
pnpm backend:pm2:start
pnpm backend:pm2:save
```

以上命令从仓库根目录运行。PM2 只启动已经构建好的 Go 二进制，重启时不会重复编译；`start` 和 `restart` 命令会在切换版本前先完成构建。

常用管理命令：

```bash
pnpm backend:pm2:status
pnpm backend:pm2:logs
pnpm backend:pm2:restart
pnpm backend:pm2:stop
pnpm backend:pm2:delete
```

PM2 配置位于 `server/ecosystem.config.cjs`，进程名为 `cny-warden-api`。标准日志写入 `server/logs/api.log`，错误日志写入 `server/logs/api-error.log`。如需登录后自动恢复，可按 PM2 输出执行一次 `pm2 startup`，然后再次运行 `pnpm backend:pm2:save`。

仅开发调试、需要让进程占用当前终端时，可运行 `pnpm backend:dev`；不要与 PM2 实例同时运行。

服务地址为 `http://127.0.0.1:17830`，SQLite 文件默认位于 `data/cny-warden.sqlite`。数据库使用 WAL，行情请求会批量合并；基金净值、搜索、公告和指标分别使用适合其更新频率的缓存周期，外部接口故障时优先返回旧缓存。标的行情保留 2 年，组合快照保留 5 年。

持仓、份额、成本、目标比例和分类字段保存在 `portfolio_state` 表中。`PUT /api/v1/portfolio` 原子替换整个组合并递增版本号，避免批量录入或导入时出现半完成状态。Chrome 扩展中的副本只用于首次迁移和失败恢复。

组合建议由 `apply-shengjing-portfolio-method` skill 的程序化适配驱动：先检查单票与行业集中度，再结合目标仓位和历史估值分位；低估低配但尚未完成公司质地验证的标的只进入“复核后补仓”清单。默认按半年到一年做低频再平衡，硬集中风险和投资逻辑破坏除外。skill 的项目源文件位于 `skills/apply-shengjing-portfolio-method/`。

DeepSeek 在确定性组合建议之上进行第二层复核。后端为全部股票补充 Tushare 多期财务指标、东方财富公告线索和巨潮定期报告目录，并为优先标的抽取重点年报章节。模型必须使用后端给出的来源 ID 和真实页码；未知来源、证据数量不足或单一来源的结论会被后端降级为“待验证”。模型不能修改持仓主账本、参考金额或执行交易。

股票质地按竞争地位、增长来源、股东与资本配置三个维度评级：三项均由多来源支持为 A，两项支持且无破坏证据为 B，证据不完整为 C，任一维度存在多来源破坏证据为 D；非股票为 N。只有 A 级且同时满足低估、低配和集中度约束时，模型建议才可能保留为“分批加仓”。默认每天本地时间 01:30 自动运行一次，可通过 `CNY_WARDEN_AI_DAILY_*` 环境变量调整。自动财报补齐紧随持仓复核串行执行，不再在后端启动时调用 DeepSeek；详情页手动刷新仍可即时执行。

财报解读使用独立的 `analyze-zhangxinmin-financial-report` skill，分为战略与资源配置、经营资产质量、利润质量、现金流量质量、资本结构风险、集团结构治理和前景七部分。报告证据必须引用巨潮 PDF 中实际提取到的页码；不存在的来源和页码会被后端删除。后台每日检查全部股票，但缓存键包含报告 ID，因此没有新报告时不会重复调用 DeepSeek。

市场扫描默认每周二、周五本地时间 02:30 运行，与 01:30 的持仓/财报任务错开。当前 DeepSeek 官方单价不再按调用时段打折，因此凌晨运行用于错开负载；若未来恢复分时优惠，这组调度无需修改。成本控制来自批处理、结构化短输入、12 小时新闻/公告/宏观缓存、21 天财务指标缓存与月度硬预算。默认使用 `deepseek-v4-flash`，市场扫描预算为每月 160 元；达到上限会立即停止后续批次，已有评级继续可用，未覆盖标的显示 N。批量筛选没有完整年报附注、竞争地位与治理证据，所以最高只给 B；A 级必须进入详情页完成正式报告和治理证据复核。

评级使用三层证据：公司财务与估值、近 45 日新闻/公告、宏观与市场环境。模型只能引用后端下发的证据 ID，后端会删除伪造或串票引用。新闻标题仅作线索；重大监管、退市、造假、债务与持续经营公告会降低置信度并触发人工核验，但不会仅凭单条消息直接判定退出。正面新闻不能覆盖财务或治理缺陷，宏观逆风只调整风险与仓位节奏。

## API

### 交易日盘前 Bark 通知

设置 `CNY_WARDEN_PREMARKET_ENABLED=true` 和 `CNY_WARDEN_BARK_PLANS_PATH` 后，由 Go 后端每天北京时间 **09:10** 开始准备盘前通知。时间可用 `CNY_WARDEN_PREMARKET_HOUR/MINUTE` 调整，但必须早于 09:25。后端读取 market-platform 的 `attention-timely` / `bark-attention-timely` 预案，只发送 Bark P1 `timeSensitive`，沿用设备、铃声和分组；不修改上游预案，也不路由至其他通知通道。密钥不写入日志或 API。

Tushare `trade_cal` 确认交易日及前一交易日，缓存 24 小时；休市不发送，日历缺失不按工作日猜测。盘前独立拉取持仓行情、估值，使用凌晨任务的质地复核并重新执行现金/集中度/估值限制，加仓候选额外刷新公告。没有候选也会发送持有或暂缓结论。过期研究、行情缺失、新公告待核验均不会生成加仓操作；长假后仍受现有 72 小时行情门槛约束。盘前不启动新的 DeepSeek 长任务，不改持仓、目标或现金，不自动下单；未入账的追加资金不计入额度。

SQLite `premarket_runs` 保存每日结果和发送状态。09:10–09:25 内启动可补发，09:25 后不补发。明确失败最多尝试 4 次、间隔至少 2 分钟；已获 Bark 接受的日期不重发。网络超时、未知响应或发送中崩溃可能已经被 Bark 接受，因此记录 `unknown` / `sending` 并停止自动重发，无法保证恰好一次送达。`sent` 只表示 Bark 接口接受，不证明手机展示。电脑需在盘前开机联网、PM2 服务保持运行；本功能不会唤醒休眠机器。

- `GET /api/v1/notifications/premarket`：配置健康状态、今日持久化结果（不含密钥）。
- `GET /api/v1/notifications/premarket/preview`：按当前数据预览，不发送、不占用每日去重记录。
- `POST /api/v1/notifications/premarket/test`：显式发送一条 P1 接入测试，不包含操作建议，不占用每日去重记录。

协议依据：[Bark 请求参数](https://github.com/Finb/Bark/blob/master/docs/params.md)、[Tushare 交易日历](https://tushare.pro/document/2?doc_id=26)。

### 业务接口

- `GET /healthz`
- `POST /api/v1/quotes`
- `GET /api/v1/search?q=茅台`
- `GET /api/v1/announcements?code=600519&limit=20`
- `GET /api/v1/quality-evidence?code=600519`：主营构成、分红、质押与重要股东增减持（单接口失败会降级为 warning）
- `GET /api/v1/research?code=600519`
- `GET /api/v1/reports?code=600519&limit=12`
- `GET /api/v1/report-analysis/latest?code=600519`
- `POST /api/v1/report-analysis`，请求体 `{"code":"600519","force":false}`
- `GET /api/v1/market/stocks?page=1&pageSize=50&market=创业板&grade=B&stateCapital=central&sort=rating`
  - `stateCapital` 可选：`central`、`local`、`state`、`non_state`
- `POST /api/v1/market/refresh`
- `GET /api/v1/market/scan/status`
- `POST /api/v1/market/scan`，请求体 `{"force":false}`；任务异步执行
- `POST /api/v1/classifications`
- `POST /api/v1/valuations`
- `GET /api/v1/history?instrumentId=CN:STOCK:SH:600519&limit=240`
- `GET /api/v1/portfolio`
- `GET /api/v1/portfolio/advice?force=false`
- `GET /api/v1/portfolio/ai-analysis/latest`
- `POST /api/v1/portfolio/ai-analysis`，请求体 `{"force":true}`
- `PUT /api/v1/portfolio`
- `POST /api/v1/portfolio/snapshots`
- `GET /api/v1/portfolio/snapshots?limit=2000`

若设置 `CNY_WARDEN_API_KEY`，扩展的数据设置中也需填写同一个值。Tushare Token 和 DeepSeek API Key 仅通过环境变量读取，不应提交到 Git。建议定期轮换外部服务密钥。
