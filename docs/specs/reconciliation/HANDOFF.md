# 多源流水导入与对账 · 会话交接

2026-12-22 · Awei2773/ezbookkeeping · 分支 `feat/multi-source-reconciliation` · 原生代码及 S04 复跑基线 `a0dab1e`

**接手位置**　当前处于测试基础设施设计阶段。用户已确认 TD01–TD24。S04 已完成设计和隔离实验，TD25–TD32 仍待用户决策。本次归档不代表同意 S04 方案。尚未开始 S05、S06 或 Phase 0 正式开发。

**下个会话可以直接使用的提示词**

> 请先阅读 docs/specs/reconciliation/HANDOFF.md 并核对当前分支。用中文接续 ezBookkeeping 测试基础设施专项。先检查最新消息有没有明确确认 TD25–TD32。未确认时只简述 S04 的权衡和待决项，不重复前 24 项。确认后进入 S05，给出 TDD、双模式 E2E、CI 准入与覆盖率设计及推荐决策。沿用本分支和现有用例 ID，不使用私有账单，不把隔离探针当正式实现。经评审后再做 S06 与 Phase 0。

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

**优先顺序**　已确认的后续决策优先于旧草案。TD20 采用每用户唯一的 `(uid, requestId)`，操作类型进入内容摘要。S03 覆盖 S02 中的简化重试，已知执行失败走 retry，新请求引用旧命令。响应未知时先查原请求。S04 仅为推荐设计。正式 API 还需核定错误码，禁止复用演示 990xxx。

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
| S04 · TD25–32 | 待确认 | TD25 独立文件及只读回查，TD26 真实迁移，TD27 三类事务，TD28 三层防重，TD29 并发与 epoch，TD30 四类故障，TD31 一致性核验，TD32 按数据库引擎放行 |
| S05 | 下一设计专项 | 接续编号 TD33。定义红绿重构证据、测试分层、Mock 与 Go 双模式、移动和桌面视口、PR 与夜间任务、覆盖率、报告、失败阻断和 AGENTS.md 建议 |
| S06 | 待整合 | 校对需求至测试矩阵，按 A01 环境、A03 最小契约、A02 Mock、A04 数据库、A05 浏览器、A06 CI 拆计划。列出目标、依赖、文件、步骤、命令、验收和回退 |
| Phase 0 | 未开始正式开发 | 先验证测试工具能拦截故意错误，再进入业务 TDD。没有正式对账 Vue、Go 路由、数据库迁移、Mock 启动脚本或新 CI 门禁 |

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

## 5　下一次交付的检查点

1. 首先核对分支最新提交，不要从 main 重新分叉。不要将旧版探针重复当作待开发任务或把它直接当生产代码。
2. S05 的覆盖率候选值为新增 Go 核心语句 90%、前端业务行 85%、分支 80%，尚未获确认。资金不变量逐项验收，不能用覆盖率代替。CI 真正阻止合并还取决于仓库必需检查设置。
3. 设计 CI 时检查 build.sh、.github/workflows/build-non-main-branch.yml、vitest.config.ts。避免静默跳过测试。模拟启动先处理三个入口的 server_settings.js，再启动 MSW 与 Vue。真实模式禁止 worker 接管。
4. 后续最小业务闭环优先 T13。组合消费第二分量失败后无半笔入账，重试后重登原生列表看见两笔出资。补做 T12、T14、V03、V04，再推进四源解析和端到端回读。部署数据库类型待核实。
