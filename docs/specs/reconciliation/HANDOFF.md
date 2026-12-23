# 多源流水导入与对账 · 会话交接

2026-12-23 · Awei2773/ezbookkeeping · 开发分支 `feat/multi-source-reconciliation-s05`（自 `feat/multi-source-reconciliation` 切出）· 交接基线 `8dda80a`

**接手位置**　设计全部确认（S01–S06、TD01–TD41）。Phase 0 部分完成：Docker 测试工具链（Go 1.27.3 + gcc/CGO 镜像）与 `scripts/test-reconciliation.sh doctor`、对账 OpenAPI 契约与生成的 TS 类型、mock 服务（`tests/mock/`：应用外壳只读接口 + 对账 API，内存态合成数据）、真实 App 的 mock 模式（`vite.config.mock.ts`）。演示链 P1→P2→P4 已在真实桌面页面跑通：交易列表工具栏「多源对账」→ 选择文件/载入示例账单 → 分析 → 四组预览 → 一次确认 → 原生交易列表回读。mock 与 app 均在 Docker（`mock`:8787、`app-mock`:5173；`docker compose -f docker-compose.test.yml up -d mock app-mock`）。vite 已由 8.3.5 降至 7.3.8（vite8 rolldown 在本机预构建死锁），mock 模式去掉 checker/PWA。P1 仍缺设计项：选期间/账户、模板/页数/错误位置、失败文件隔离与重传、按账户×月覆盖矩阵、跨月候选范围；来源识别按文件名，四源真实解析未做。P3/P5–P10、M7–M9 未做。宿主机不装 Go/Poppler。

**下个会话可以直接使用的提示词**

> 请先阅读 docs/specs/reconciliation/HANDOFF.md 并核对当前分支。用中文接续 ezBookkeeping 多源对账项目。设计已全部确认（S01–S06、TD01–TD41）。已有真实 App mock 模式演示（Docker：mock:8787、app-mock:5173）与 P1→P2→P4 链路；下一步按计划补全 P1（选期间/账户、模板/页数/错误位置、失败隔离重传、覆盖矩阵、跨月候选）或继续 P3/P5–P10，以及 Phase 0 剩余 M7–M9。沿用现有用例 ID，不用私有账单，隔离探针不当正式实现。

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
| Phase 0 | 部分完成 | 工具链、doctor、契约+TS 类型、mock 服务、App mock 模式与 P1→P2→P4 演示已落地；P1 仍有设计差距；M7–M9 待续 |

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

### 多源对账演示（Docker）

```bash
docker compose -f docker-compose.test.yml up -d mock app-mock
# mock: http://127.0.0.1:8787   app-mock: http://<宿主机IP>:5173/desktop.html
```

- 打开 `desktop.html`，任意用户名/密码登录（mock 不校验）。
- 交易列表 →「多源对账」→ 选择文件（或「载入示例账单」）→ 分析 → 四组预览 →「确认入账 (N)」→ 列表回读合成交易。
- 合成样本在 `testdata/reconciliation/`；mock 为内存态，重启 `mock` 容器即复位。
- mock 不解析真实文件内容，按来源类型返回合成结果；来源类型按文件名推断。真实四源解析属 Phase 1。
- 真实 App 以 mock 模式运行：`vite.config.mock.ts` 复用主配置，`/api` 与 `server_settings.js` 代理到 mock，放行 `.fan-family.fnos.net`，去掉 checker/PWA；vite 固定 7.x（8.3.5 rolldown 预构建会死锁）。

## 5　下一次交付的检查点

1. 首先核对分支最新提交（单个合并提交），不要从 main 重新分叉。不要将旧版探针重复当作待开发任务或把它直接当生产代码。
2. P1 按 `pages.md` 补齐剩余项：选期间/账户；每份列模板/页数/错误位置；失败文件隔离与重传；按账户×月覆盖矩阵（缺失/部分/明确零流水/完整）；跨月候选范围。真实四源解析（PDF/XLSX/CSV）属 Phase 1，当前来源按文件名推断、结果为 mock 合成。
3. 继续 Phase 0 剩余 M7–M9（Go 数据库夹具、Playwright 双模式、CI 门禁）与 P3/P5–P10 页面。资金不变量逐项验收，不能用覆盖率代替。S05 覆盖率候选值（Go 核心语句 90%、前端业务行 85%、分支 80%）尚待确认。部署数据库类型待核实。
4. 演示/mock 见第 4 节；mock 为内存态，重启复位；vite 固定 7.x（8.3.5 rolldown 预构建死锁），mock 模式已移除 checker/PWA。CI 设计仍需检查 build.sh、.github/workflows/build-non-main-branch.yml、vitest.config.ts，避免静默跳过测试。
5. 后续最小业务闭环优先 T13，再补 T12、T14、V03、V04，再推进四源解析和端到端回读。
