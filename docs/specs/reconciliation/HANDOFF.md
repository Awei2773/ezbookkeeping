# 多源流水导入与对账 · 会话交接

2026-12-28 · Awei2773/ezbookkeeping · 开发分支 `feat/multi-source-reconciliation-s05`（自 `feat/multi-source-reconciliation` 切出）· 交接基线 `8dda80a`

**接手位置**　设计全部确认（S01–S06、TD01–TD41）。Phase 0 部分完成：Docker 测试工具链（Go 1.27.3 + gcc/CGO 镜像）与 `scripts/test-reconciliation.sh doctor`、对账 OpenAPI 契约与生成的 TS 类型、mock 服务（`tests/mock/`：应用外壳只读接口 + 对账 API，内存态合成数据）、真实 App 的 mock 模式（`vite.config.mock.ts`）。桌面 `/reconciliation` 工作台覆盖 P1–P10：概览、交易、导入、预览、结果、待核、账户、对账单（期末凭证/期初/差异/历史）、覆盖、统计、批次撤销、投资、绑定与规则；本轮已完成：

- 桌面导入改为**真实任意文件上传**：批次创建 → multipart 上传 → 分析 → 预览 → 提交；失败文件隔离并支持重传；mock 不读文件内容，从项目内 `tests/mock/reconciliation-demo.json` 按来源类型回显示例解析/预览结果，仅文件名含“缺页/不完整”时模拟失败。
- 导入不再要求先选月份：上传页只保留账户范围和文件；预览页文件明细中的「流水范围」是解析得到的起止日期，可直接修改，并随 `commit.fileRanges` 提交。预览页不再新增「识别期间」或「覆盖确认」模块。
- 移除工作台以及原交易列表中的「示例文件」「载入示例账单」「填入示例」「重置演示账本」「模拟组合支付失败」「模拟已有期初」等 mock 专用入口；原 P1/P2 对话框已删除。交易列表保留原有「导入」按钮，不再显示新增的「对账工作台」按钮；多源对账从顶栏天平图标进入 `/reconciliation`。
- 工作台 P1–P10 全部改走正式接口（按页面拆分的只读模型 + 领域操作接口），前端不再调用 `workspace.json`、`workspace/preview.json`、`workspace/action.json`；接口清单见 [工作台接口契约](workbench-api.md)。mock 提交后同时投影到原生交易/账户/对账单接口，供原生页面回读。
- 新增手机端 mock 页面：从手机首页「对账工作台」进入 `/reconciliation`，首期覆盖总览、交易、待核（金额差异/待处理/待分类）和账户余额确认；现有账户对账单页“更多”菜单新增「核对余额」入口。手机端不做文件导入（与已确认首期范围一致）。
- 工作台期间默认使用 mock 启动时的自然月（本轮为当前月），页面日期与覆盖天数动态计算；mock 重启复位。
- `vite.config.ts` 已完成 Vite 7 配置迁移（`rollupOptions` + `manualChunks`），`vue-tsc --noEmit` 通过。

仍未完成：Go 正式对账接口/持久化（P1–P10 接口目前只在 mock 实现）、真实四源解析、Phase 0 M7–M9，以及原生分类统计/趋势/资产曲线接口（首页本月收支、原生交易、账户、对账单已可回读）。宿主机不装 Go/Poppler。

**下个会话可以直接使用的提示词**

> 请先阅读 docs/specs/reconciliation/HANDOFF.md 并核对当前分支。用中文接续 ezBookkeeping 多源对账项目。设计已全部确认（S01–S06、TD01–TD41）。已有真实 App mock 模式演示（Docker：mock:8787、app-mock:5173）；桌面与手机端对账页面均走正式接口（见 docs/specs/reconciliation/workbench-api.md），导入为任意本地文件 multipart 上传，mock 生成示例解析效果。下一步：补 Phase 0 剩余 M7–M9，按 business TDD 落地 Go 正式接口/持久化与四源解析，或接入原生统计汇总。沿用现有用例 ID，不用私有账单，隔离探针不当正式实现。

## 1　范围与验收终点

Linux 自托管的人民币个人账本。手工导入招行储蓄卡 PDF、招行信用卡 PDF、微信 XLSX、支付宝 CSV。按真实资金事件去重、补证和合并，导入后重新登录，从原生交易、账户和统计页核对。先看流水，核对余额独立操作。邮箱自动收件、安卓通知及月账单核实属于后续范围。所有公开样例均用于演练，勿上传真实账单、个人标识、密码、下载令牌或真实账本。

| 阅读顺序 | 权威材料和用途 |
|---|---|
| 1 | [主规格](../multi-source-reconciliation.md)、[Q1–Q37 与账户映射](decisions.md) 说明用户故事、四源及十一账户 |
| 2 | [详细设计 v1.0](design-v1.md) 涵盖 M01–M12、存储和接口、T/R/V 验收。[决策检索](decisions.html) 可离线按模块查 D01–D138、D41 的 8 条细则和 6 条解析专项 |
| 3 | [可操作原型](prototype.html) 下载后由浏览器打开。用合成数据和本机存储。原型为独立 HTML，尚未接入正式 Vue。[旧版页面说明](pages.md) 与截图仅作早期参考 |
| 4 | [一致性审查](review-v1.md) 列出验收范围差异、未实现项和写账前验证条件。结合 [S03](testing/S03-contract.md) 解读旧版[行为契约](contracts.md) |
| 5 | [测试总体设计](testing/S01-overview.md)、[Mock 与数据集](testing/S02-mock.md)、[接口契约](testing/S03-contract.md)、[数据库故障注入](testing/S04-database.md) |
| 6 | [33 项场景清单](testing/_probes/s02/cases.json) 及 [OpenAPI](testing/_probes/s03/reconciliation.openapi.yaml)。一期 T01–17、R01–09、V01–06 共 32 项，R10 后置。清单只描述预期，不代表已通过 |
| 7 | [S05 测试分层/TDD/CI](testing/S05-ci-tdd.md)、[S06 执行计划](testing/S06-plan.md)：TD33–TD41 已定，A01–A06 里程碑与需求-测试矩阵 |

**优先顺序**　已确认的后续决策优先于旧草案。TD20 采用每用户唯一的 `(uid, requestId)`，操作类型进入内容摘要。S03 覆盖 S02 中的简化重试，已知执行失败走 retry，新请求引用旧命令。响应未知时先查原请求。S04 已确认（TD25–TD32）。正式 API 还需核定错误码，禁止复用演示 990xxx。

## 2　不能丢失的业务约束

- 每次真实发生一条身份。银行无稳定号时按完整记账日有序比对，保留同额多次。金额精确到分，时间按源保留精度。付款平台是渠道，实际出资决定账户。未知分量和竞争候选需裁决。
- 预览按新增、合并、存疑、忽略分组，默认选择前两组。正常导入只点一次确认。取消选择留待处理，已手改和主动清空受保护。金额、账户、撤销、期初变更需要明确确认。
- D41 普通写入按不可拆分事件开事务，组合支付所有分量一起成功。退款是独立事件，受原单依赖约束。校正按基准与受阻项共同提交，撤销按闭合依赖组处理。手记、周期任务、清账都要受并发保护。
- 文件覆盖与已处理资金范围分离。缺段长度按日期计算。3 月期末 490，只有下旬转出 80 时可推至 21 日初 570。全月流入 20、流出 130 后期初为 600。4 月另扣 30 后当前为 460。若更早历史净增 100，账户启用基准为 500。
- 模拟组合消费 75 退款 20，单项净额 55。全账本五份文件为 203，补中旬为 183，书店纠错后为 185。投资本金按转账处理。独立补投演练采用合成日期与金额，追加不冲失败计划，改分配不得产生新扣款。

## 3　测试决策与未决项

| 阶段 | 状态 | 结论 |
|---|---|---|
| S01 · TD01–10 | 已确认 | 隔离 Linux 开发、CI 回归、部署终验。MSW、OpenAPI、Vitest、Vue Test Utils、jsdom、Go testing、Testify、临时 SQLite、Playwright。核心资金逻辑严格 TDD |
| S02 · TD11–16 | 已确认 | Node 与浏览器共用处理器，模拟模式独立端口，拒绝未声明 API，显式故障脚本。合成、私有脱敏、真实数据分层。固定独立预期与负向对照 |
| S03 · TD17–24 | 已确认 | OpenAPI 3.1 生成 TS 类型，Go 手写 DTO。复用原生响应及交易查询。命令与事件结果分开。结构、业务语义、兼容性、负向对照进 CI |
| S04 · TD25–32 | 已确认 | TD25 独立文件及只读回查，TD26 真实迁移，TD27 三类事务，TD28 三层防重，TD29 并发与 epoch，TD30 四类故障，TD31 一致性核验，TD32 按数据库引擎放行 |
| S05 · TD33–41 | 已确认 | 见 `testing/S05-ci-tdd.md`：红绿证据、四层边界、双模式 E2E、视口矩阵、PR/夜间任务、覆盖率、报告归档、失败阻断、AGENTS.md |
| S06 | 已确认 | 见 `testing/S06-plan.md`：32 场景矩阵 + Phase 0 里程碑 M0–M9（目标、依赖、文件、步骤、命令、验收、回退） |
| Phase 0 | 部分完成 | 工具链、doctor、契约+TS 类型、mock 服务、App mock 模式、桌面/手机对账 mock 页面已落地；正式 Go 后端与 M7–M9 待续 |

## 4　复跑与证据

在仓库根目录执行。需要 Linux amd64、Node 24、npm 11、Go 1.27.3、CGO、gcc、git、tar 及依赖下载能力或缓存。S04 固定从本地 Git 导出 a0dab1e，浅克隆需要补齐该提交。脚本使用临时副本，改动当前分支代码后须另写随 HEAD 运行的正式测试。

```bash
set -eu
root=$(git rev-parse --show-toplevel)
cd "$root"
git status --short --branch
git log -1 --oneline
p=docs/specs/reconciliation/testing/_probes
(cd "$p/s02" && npm ci --ignore-scripts --no-audit --no-fund && npm test && npm run test:browser && node negative.mjs)
(cd "$p/s03" && npm ci --ignore-scripts --no-audit --no-fund && npm run types && npm test)
S04_RACE=1 bash "$p/s04/run.sh" "$root" 20
```

| 验证范围 | 最近观察 | 限制 |
|---|---|---|
| [S02](testing/_probes/s02/README.md) | Node 与 Chromium 分别通过同一套 21 条断言，1 分误差可检出 | 事件层脚本，不读取真实四源文件 |
| [S03](testing/_probes/s03/README.md) | MSW 和 Go 各 16 次请求、7 类错误检出，响应一致 | 独立测试替身，未接入 Gin 或真实认证 |
| [S04](testing/_probes/s04/README.md) | 6 组探针 20 轮及单次 race 通过 | 创建和余额变动走原生 doCreateTransaction，命令、租约、业务身份及映射为 probe 表。真实调度、迁移、M09 和 M11 仍需开发 |
| 原项目基线 | 此前 Vitest 14 文件 38,685 项通过。按 BUILD_PIPELINE=1 CHECK_3RD_API=0 跑 Go 有 41 包通过，pkg/cron 失败 | 沙箱枚举网卡被拒。未关闭外部汇率时另有 exchangerates 失败。需在普通 Linux runner 复验，不得宣称全仓通过 |
| 本轮对账改动 | `npx vitest run`：16 文件、38,717 项通过；`NODE_OPTIONS=--max-old-space-size=3584 npx vue-tsc --noEmit`：通过；无头 Chromium 桌面端：上传页无年月选择、任意图像文件按 `tests/mock/reconciliation-demo.json` 回显、预览页 12 个可编辑流水范围输入、修改范围随 `commit.fileRanges` 提交、交易列表仅保留原「导入」按钮且原导入对话框可正常打开 | 仅验证 mock 模式；尚未运行 Go 测试与真实四源解析；跨年流水范围来自 mock JSON，真实事件仍为既有样例 |

### 多源对账演示（Docker）

```bash
docker compose -f docker-compose.test.yml up -d mock app-mock
# mock: http://127.0.0.1:8787   app-mock: http://<宿主机IP>:5173/desktop.html
```

- 打开 `desktop.html`，任意用户名/密码登录（mock 不校验）。顶栏天平图标进入 `/reconciliation`；交易列表的「导入」保持原单文件导入行为不变。
- 多源导入：选择账户，然后从本机选择任意文件（真实 `<input type=file>` 或拖放），点「解析文件」→ 预览（文件解析表、可编辑流水范围、失败文件隔离/重传、四组事件）→「确认入账 (N)」→ 结果页。mock 不读取文件内容，从项目内 `tests/mock/reconciliation-demo.json` 任意文件按来源类型（储蓄卡/信用卡/微信/支付宝）依次占用示例角色并回显解析结果；三份储蓄卡文件 + 微信 + 支付宝 + 信用卡可演示完整覆盖与「期初 600 → 凭证 490 → 当前 460」链路。文件名含“缺页”或“不完整”会模拟解析失败并可重传。mock 通过 `server_settings.js` 的 `m:1` 启用轻量上传（同名 1 字节占位文件），真实后端不返回该标志，前端上传原始文件。
- 工作台其余页面：待核中心（金额差异/待处理/待分类）、账户余额与对账单（期末凭证、期初预览与确认、差异、历史）、覆盖、统计、导入批次（撤销预览/受保护项/重开）、投资管理、账户绑定与规则。手机端打开 `mobile.html`，从首页「对账工作台」进入同一套 mock 接口，首期支持查看、裁决和余额确认；账户对账单页“更多”菜单有「核对余额」。
- 旧示例入口、演示账本重置按钮、模拟失败开关均已移除；mock 初始只有 5 个账户和 2 条手工记录，重置请重启 mock 容器。
- 合成样本在 `testdata/reconciliation/`；mock 为内存态，重启 `mock` 容器即复位。
- mock 不解析真实文件内容，按来源类型返回合成结果；来源类型由上传时的选择决定，未选择时按文件名/扩展名推断。真实四源解析属 Phase 1。
- 真实 App 以 mock 模式运行：`vite.config.mock.ts` 复用主配置，`/api` 与 `server_settings.js` 代理到 mock，放行 `.fan-family.fnos.net`，去掉 checker/PWA；vite 固定 7.x（8.3.5 rolldown 预构建会死锁）。

## 5　下一次交付的检查点

1. 首先核对分支最新提交（单个合并提交），不要从 main 重新分叉。不要将旧版探针重复当作待开发任务或把它直接当生产代码。
2. 对账页面已按 `pages.md` 覆盖 P1–P10，接口按 [workbench-api.md](workbench-api.md) 执行；桌面与手机端都走同一批接口。真实四源解析（PDF/XLSX/CSV）属 Phase 1，当前结果仍为 mock 合成。
3. 继续 Phase 0 剩余 M7–M9（Go 数据库夹具、Playwright 双模式、CI 门禁），按 workbench-api 落地 Go 正式接口与 Gin/SQLite 持久化。资金不变量逐项验收，不能用覆盖率代替。S05 覆盖率候选值（Go 核心语句 90%、前端业务行 85%、分支 80%）尚待确认。部署数据库类型待核实。
4. 演示/mock 见第 4 节；mock 为内存态，重启复位；vite 固定 7.x（8.3.5 rolldown 预构建死锁），mock 模式已移除 checker/PWA。CI 设计仍需检查 build.sh、.github/workflows/build-non-main-branch.yml、vitest.config.ts，避免静默跳过测试。
5. 后续最小业务闭环优先 T13，再补 T12、T14、V03、V04，再推进四源解析和端到端回读。

## 6　2026-12-28 真实 Go 后端进展

本轮已把工作台从 mock 接到真实 Go 后端，并在真实 SQLite 上完成“上传四源合成样例 → 分析/预览 → 修改流水范围 → 确认入账 → 进度/结果 → 原生交易/账户/对账单/待核/覆盖/批次回读 → 重新登录仍存在”的验证闭环：

- `pkg/models/reconciliation.go` 新增批次、文件、预览、命令、入账映射、期末凭证、期初基准、设置、商户规则、待核项表；`cmd/database.go` 注册迁移。
- `pkg/reconciliation` 提供纯逻辑（金额转分、日期/范围校验、覆盖按日期证据计算、事件分组、来源身份）；`pkg/converters/reconciliation` 提供招行储蓄卡 PDF（`pdftotext -layout`）、招行信用卡 PDF、微信 XLSX（复用 Excelize 数据读取）和支付宝 CSV（复用 CSV 读取，兼容 UTF-8/GB18030）的真实解析。
- `pkg/services/reconciliation.go` 与 `reconciliation_workspace.go` 实现批次创建、multipart 上传、分析、预览、提交、进度、重试、待核裁决、分类修改、期末凭证、期初预览/确认、投资与设置等读写；`pkg/api/reconciliation.go` 绑定全部 `/api/v1/reconciliation/*` 路由并在 `cmd/webserver.go` 按 `enable_reconciliation` 注册。
- 配置新增 `enable_reconciliation`、`enable_reconciliation_write`、`max_reconciliation_file_size`；测试镜像与运行镜像加入 `poppler-utils`。SQLite 连接去掉 `cache=shared` 并增加 `_busy_timeout`，修复并发上传/注册时的表锁失败。
- 前端 P3 金额差异卡片改为使用服务端返回的 `handAmount/billAmount/diff`，不再写死 16/18 元；其余页面沿用现有契约。
- 新增 `tests/e2e/reconciliation-real.mjs`（完整导入与回读）、`tests/e2e/reconciliation-real-errors.mjs`（失败文件、重复文件、非法流水范围、过期预览、重复请求、跨用户访问、撤销/重开/恢复的真实 HTTP 错误路径）、`scripts/e2e-reconciliation-real.sh`、`.github/workflows/reconciliation.yml`，以及合成夹具 `testdata/reconciliation/fixtures/` 和生成器 `scripts/reconciliation-fixtures/`。

本轮明确未完成/限制：

- 支付方式线索（微信/支付宝的零钱、余额、银行储蓄卡、信用卡等）解析为实际出资账户与分项金额；组合支付按多个原生交易在同一事件事务中入账；无法解析、账户不明确、分项合计不符或存在已入账分量时进入待核。微信/支付宝中由银行卡实际出资的行不再错误记到平台钱包。
- 退款通过“原交易订单号”显式关联，缺失时按同账户、金额、日期和商户相似度做唯一匹配；找不到、多个候选、超过原交易金额或累计退款超额时进入待核。提交按依赖顺序先原单后退款，并再次校验累计上限；撤销原单时必须连同未撤销退款一起选择，先撤退款再撤原单。
- 同账户同日同额的精确候选使用全局一对一分配：单候选直接合并，存在竞争或等价解时整组待核，不按文件行顺序抢占；已入账或待提交的平台出资分量与银行卡流水按账户、金额和日期匹配，银行侧重复流水不再重复入账。
- 批次撤销（`batches/undo.json`）、重开（`batches/reopen.json`）和待核恢复（`events/resolve.json` 的 `resume/retry`）已支持；转账交易、被手改交易、期初基准已确认事件以及被其他批次引用的事件受保护并返回 409，撤销后的原件证据仍保留在批次历史。

当前明确限制：

- 组合支付跨来源证据目前只按同账户、同金额、同日期进行分量抑制；没有独立的证据/资金变动/分配明细表，平台订单与银行流水的多对多证据关系仍不能逐条审计。
- 同额竞争基于当前可用的同账户/同日/同额及描述证据；没有人工重新关联、解除关联或合并组的完整操作接口。
- 投资计划/估值/分配目前是持久化设置，不含定投到期项、实扣分配与超额校验；邮箱收件、Android 通知、分类规则回放不在本轮范围。
- 契约保持现有前端/OpenAPI 不变；真实后端不返回 `server_settings.js` 的 `m:1`。

## 7　2026-12-29 历史期间浏览与时间区间统计

在 `feat/multi-source-reconciliation-s05` 上补齐了工作台的历史期间能力：

- **后端期间参数**：meta/overview/rows/coverage/review/accounts/statements 只读接口支持 `?period=YYYY-MM`；服务层新增按期间/区间加载，覆盖、对账单、账户净额、交易行均按所选期间重算。`/stats.json` 支持 `period` 单月或 `start_period`/`end_period` 闭区间，非法期间或起止倒置返回 400。
- **前端真实期间选择**：工作台顶部接入真实月份输入、上一月、下一月与「本月」；统计页增加单月/区间切换以及起止期间选择和错误提示；移除交易页下一月演示行与对账单页硬编码的期后行、演示说明，改用后端 `afterRows`。
- **测试**：新增 `TestReconciliationHistoricalMultiSourceImportAndPeriodReadback`，真实导入 2026-10、2026-11 的四类来源文件，验证原生账本按月回读、工作台按期间返回 rows/coverage/statements/meta、统计单月与区间汇总及非法期间错误；扩展 `tests/e2e/reconciliation-real.mjs` 覆盖真实 API 期间参数、月份导航和统计区间选择。

本轮验证：

- `go test ./pkg/services ./pkg/api ./pkg/reconciliation ./pkg/converters/reconciliation -count=1` 通过（services 约 495s）。
- `npx vitest run`：16 个文件、38,719 项通过。
- `NODE_OPTIONS=--max-old-space-size=3584 npx vue-tsc --noEmit` 通过。
- `bash scripts/e2e-reconciliation-real.sh`：`reconciliation-real.mjs` 与 `reconciliation-real-errors.mjs` 均通过。

已知限制：mock 模式仍只服务当前自然月；历史期间浏览与统计区间以真实 Go 后端为准。

## 8　2026-12-29 长周期多源数据导入修复

针对一年期三源账单（微信 XLSX 676 行、支付宝 CSV 798 行、招行交易流水 PDF 639 行）的排查与修复：

- **前端超时**：`analyze.json` 与预览读取原先走默认 10s 超时，长周期数据在后端仍在处理时前端就报 `timeout of 10000ms exceeded`；两处改用 `DEFAULT_IMPORT_API_TIMEOUT`。
- **分析落库性能**：待核项原先逐条自动提交并各自 fsync，1474 条事件产生 719 条待核项时分析耗时约 146s；预览、待核项与批次状态改为同一数据库事务提交后，实测同批三源数据约 2.4s。
- **招行交易流水 PDF 模板**：真实 CMB 交易流水导出使用「记账日期/货币/交易金额/联机余额/交易摘要/对手信息/客户摘要」列，新增独立解析模板并校验相邻余额，639 行全部解析成功。
- **超时重试去重**：未提交批次的文件不再跨批次互相标记为重复，只做同批次去重；存在已提交同内容文件时仍按跨批次去重，超时重试或刷新后重传可重新生成预览。
- **测试**：补充 CMB 交易流水文本解析单测、未提交批次重试去重单测；真实上传一年三源数据验证预览计数为 `total=2113, new=1022, question=735, ignore=356`，三文件均 `status=ok`，浏览器端自动上传解析进入预览无超时。
