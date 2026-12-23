# S06 · 需求-测试矩阵与 Phase 0 实施计划

ezBookkeeping · 2026-12-23 · v0.1 评审稿 · `feat/multi-source-reconciliation-s05` @ `6d49b231` · 承接 TD01–TD41

**结论**　把 32 个一期场景逐条落到四层测试与 A01–A06 验收项，确认"每项需求有测试、每个测试有编号"。Phase 0 只做 A01–A06 测试基础设施并自证能拦截故意错误，不进入业务功能；A 阶段完成后按"T13 纵向闭环 → T12/T14 → V03/V04 → 四源解析 → 原生回读"的顺序进入业务 TDD。本稿只出计划，不改仓库代码。

## 1　需求-测试矩阵

层缩写：算法=纯算法（Go 表驱动或 Vitest）· 契约=OpenAPI+MSW+最小 Go 路由 · 集成=真实 SQLite 双连接 · E2E=Playwright 双模式。

| 场景 | 族 | 主要层 | 次要层 | A 验收 | 目标位置 |
|---|---|---|---|---|---|
| T01 四文件+缺页+未知状态 | 四源解析 | 集成 | 算法、E2E | A04 | `pkg/converters/*`、`pkg/reconciliation` |
| T02 区间重叠+乱序重放 | 去重组合 | 算法 | E2E | A02 | `pkg/reconciliation` |
| T03 同额两次+删对 | 去重组合 | 算法 | — | A02 | `pkg/reconciliation` |
| T04 内部转账/消费/退款 | 去重组合 | 算法 | — | A02 | `pkg/reconciliation` |
| T05 跨日跨月信用卡 | 去重组合 | 算法 | 契约 | A02、A03 | `pkg/reconciliation` |
| T06 组合分量缺失/超退 | 去重组合 | 算法 | — | A02 | `pkg/reconciliation` |
| T07 申赎与汇总 | 投资计划 | 算法 | 集成 | A02 | `pkg/reconciliation` |
| T08 补投与分配 | 投资计划 | 算法 | — | A02 | `pkg/reconciliation` |
| T09 投资快照 | 投资计划 | 算法 | — | A02 | `pkg/reconciliation` |
| T10 手改保护/补证 | 裁决分类 | 算法 | E2E | A04、A05 | `pkg/reconciliation`、`src/stores` |
| T11 缺月截断/零交易月 | 余额基准 | 算法 | — | A02 | `pkg/reconciliation` |
| T12 非空补期初 | 余额基准 | 集成 | 算法、E2E | A04 | `pkg/services`（M09） |
| T13 组合支付失败重试 | 提交撤销 | 集成 | 契约、E2E | A04、A05 | `pkg/services`（M07） |
| T14 保护撤销 | 提交撤销 | 集成 | — | A04 | `pkg/services`（M11） |
| T15 分类规则 | 裁决分类 | 算法 | E2E | A02 | `src/stores` |
| T16 换用户隔离+伪文件 | 隔离恢复 | 集成 | 契约、E2E | A04 | `pkg/services`、路由 |
| T17 原生页面回读 | 原生页面 | E2E | — | A05 | `tests/e2e` |
| R01 3月全期+4月扣30 | 余额基准 | 集成 | 算法、E2E | A04 | `pkg/services`（M09） |
| R02 同分钟同额秒精度 | 去重组合 | 算法 | — | A02 | `pkg/reconciliation` |
| R03 优惠不打收入 | 去重组合 | 算法 | — | A02 | `pkg/reconciliation` |
| R04 商户缺失+补退款 | 余额基准 | 算法 | — | A02 | `pkg/reconciliation` |
| R05 拒绝规则/关闭模型 | 裁决分类 | 算法 | 契约 | A02 | `pkg/reconciliation` |
| R06 同额补投/超额分配 | 投资计划 | 算法 | — | A02 | `pkg/reconciliation` |
| R07 期末输入边界 | 余额基准 | 算法 | E2E | A02 | `pkg/reconciliation`、`src/stores` |
| R08 缺月并发变更 | 余额基准 | 集成 | 算法 | A04 | `pkg/services` |
| R09 撤销重传/手改保护 | 提交撤销 | 集成 | E2E | A04 | `pkg/services`（M11） |
| V01 原件清理+恢复 | 隔离恢复 | 集成 | E2E | A04 | `pkg/services` |
| V02 解析精度逐行比对 | 四源解析 | 算法 | — | A02 | `pkg/converters/*` |
| V03 双会话预览过期 | 提交撤销 | 集成 | E2E | A04、A05 | `pkg/services`（M06） |
| V04 租约接管 | 提交撤销 | 集成 | — | A04 | `pkg/services` |
| V05 证券估值更正 | 投资计划 | 算法 | — | A02 | `pkg/reconciliation` |
| V06 双端统计/隐私 | 原生页面 | E2E | — | A05 | `tests/e2e` |

**校对结论**　一期 32 项均有归属，无"需求无测试"或"测试无编号"空档。R10（后续采集）属 `later` 阶段，不在本次矩阵内；安卓通知与邮箱自动收件同样后置。剩余风险见第 5 节。

## 2　Phase 0 总览与依赖顺序

开发顺序沿用 S01 §6：**A01 环境 → A03 最小契约 → A02 Mock → A04 数据库 → A05 浏览器 → A06 CI**。A01–A06 全部通过其"失败对照"自证后，才进入业务 TDD。

```mermaid
flowchart LR
  A01["A01 环境基线"] --> A03["A03 最小契约"]
  A01 --> A04["A04 数据库夹具"]
  A03 --> A02["A02 Mock 双入口"]
  A02 --> A05["A05 双模式浏览器"]
  A04 --> A05
  A05 --> A06["A06 CI 门禁与报告"]
```

## 3　各阶段细则

### A01 · 环境基线

- **目标**　一条命令核查全部工具，缺项必须指出具体名称。
- **依赖**　无。
- **文件**　新增 `scripts/test-reconciliation.sh`（`doctor` 子命令）；`docs/specs/reconciliation/testing/` 记录锁定工具版本。
- **步骤**　检查 `git / go / gcc(CGO) / node / npm / playwright(Chromium) / pdftotext(Poppler)`，输出各版本；任一项缺失退出非零并写名。
- **命令**　`./scripts/test-reconciliation.sh doctor`。
- **验收**　A01：干净机器跑通，缺 Go/编译器/Node/浏览器/Poppler 任一都报具体缺项。
- **回退**　纯只读脚本，删除即可。

### A03 · 最小契约

- **目标**　冻结最小 OpenAPI，同一契约分别校验 MSW 与最小 Go 路由。
- **依赖**　A01。
- **文件**　新增 `docs/contracts/reconciliation.openapi.yaml`、TS 类型生成产物（`src/types/reconciliation/`）、最小 Go 校验路由（先置于测试辅助包，不接正式 Gin）。
- **步骤**　按 S03 先冻结首批操作（创建批次/上传/分析/预览选择/提交/进度查询）的请求、成功体、错误体与现有响应封装；沿用 `/api/v1/reconciliation/` 前缀与 `.json` 后缀；删除必填字段或改金额类型必须被 CI 拒绝。
- **命令**　`npm run types`（生成 TS）+ 契约校验套件 + Go 路由校验。
- **验收**　A03：MSW 与 Go 各跑同一契约，改坏契约即拒。
- **回退**　删除契约文件、类型产物与校验脚本。

### A02 · Mock 双入口

- **目标**　Node 与 Chromium 共用处理器，前端在 Go 关闭时能走到预览。
- **依赖**　A01、A03。
- **文件**　新增 `tests/mock/`（`browser`、`node` 两个入口 + 共享 handlers + 会话状态 + 异常脚本）；`vite.config.ts` 增 mock 模式配置。
- **步骤**　处理 `vite.config.ts:357-403` 中三个 `server_settings.js` 入口；应用初始化前注册 MSW；模拟登录态/账户/分类/概览；移除 `/api` 代理并拒绝未声明穿透；禁用该模式 PWA 注册。
- **命令**　`node` 与 `browser` 各自跑同一断言集，覆盖超时/丢响应/重复请求/过期选择/部分失败/受保护撤销。
- **验收**　A02：未实现 API 立即失败，不请求真实服务器。
- **回退**　移除 `tests/mock/` 与 vite mock 配置。

### A04 · 数据库夹具

- **目标**　每用例独立临时库，双连接验证事务、回滚、重试、清理。
- **依赖**　A01。
- **文件**　新增 `pkg/services/` 内集成测试（复用 `doCreateTransaction` 会话路径，结论继承 S04）。
- **步骤**　`t.TempDir` 独立文件 SQLite；按真实迁移路径初始化（借鉴 S04 §1 隔离规则）；同一 session 传各分量；另开只读连接复核；注入第二分量失败断言半笔全回滚。
- **命令**　`go test -run TestS04 ./pkg/services/...`（正式命名随 HEAD 另定）。
- **验收**　A04：注入错误后错误的半笔提交被断言抓住。
- **回退**　删除测试文件，不影响生产。

### A05 · 双模式浏览器

- **目标**　Playwright 在 mock 与 real-api 两模式分别运行且能识别响应来源。
- **依赖**　A02、A03、A04。
- **文件**　新增 `tests/e2e/`（共享业务动作 + 两个 project）、`playwright.config.ts`、桌面与移动(390×844)视口。
- **步骤**　共享动作只写一组，配置两套 project；real-api 清空 worker、断言 Go 收到请求；mock 拒绝穿透。
- **命令**　`npx playwright test --project=mock`、`--project=real-api`。
- **验收**　A05：真后端若由 Mock 回应则判定失败。
- **回退**　删除 `tests/e2e/` 与配置。

### A06 · CI 门禁与报告

- **目标**　全部套件连续跑两次无残留，失败能定位，且不被仓库变量静默跳过。
- **依赖**　A01–A05。
- **文件**　新增 `.github/workflows/test-reconciliation.yml`（独立必跑任务，不挂打包构建）；`scripts/test-reconciliation.sh` 补 `fast / integration / e2e / all` 子命令；归档 JUnit/覆盖率/脱敏轨迹。
- **步骤**　`fast` 进 PR（npm + go + 契约 + 组件 + 关键双模式），全量进夜间；`required checks` 在 GitHub 分支保护单列；禁止 `--no-test`/`SKIP_TESTS` 影响本任务。
- **命令**　`./scripts/test-reconciliation.sh all`。
- **验收**　A06 + A06a：已知错误红灯、恢复转绿、两次无残留、仓库变量关闭仍执行。
- **回退**　移除 workflow，恢复原打包构建不受影响。

## 4　A 阶段之后的业务开发顺序

1. **T13 最小纵向闭环**：契约提交/查询 + Mock 演练 + 真实 SQLite 双连接事务 + 双模式 E2E + 原生列表回读两笔出资。这是贯穿四层的第一条端到端路径。
2. **T12、T14**：M09 换基准、M11 保护撤销的事务边界（复用 A04 夹具）。
3. **V03、V04**：双会话预览过期、租约接管的并发用例。
4. **四源解析 T01–T09、V02**：`pkg/converters` 纯算法 + 脱敏样本逐行比对。
5. **原生回读与隔离**：T17、V06（双端统计/隐私）、T16、V01（隔离与恢复）、裁决 T10/T15/R05。
6. **R01–R09 补全**，R10 随后续采集交付。

## 5　风险与待核实

| 项 | 现状 | 处置 |
|---|---|---|
| 部署数据库类型 | 未核实，不能假定一定是 SQLite | A04 通过 SQLite 仅是首验，DB08 按启用引擎复跑 |
| Poppler 进 CI | 需在 GitHub runner 装 `poppler-utils` | A01 doctor + A06 夜间在 ubuntu runner 显式安装 |
| 覆盖率依赖版本 | `vitest.config.ts` 声明 v8 provider，需确认 `@vitest/coverage-v8` 与 Vitest 5 匹配 | A06 落地时锁版本 |
| `pkg/cron` 测试需普通 Linux runner | 现有 `TestCronJobSchedulerContainerRepeatRun` 因 netlink 权限失败（S01 已知） | 保留原测试、不在本项放宽权限，普通 runner 复验 |
| required checks | 代码无法自证"合并被阻止" | 在 GitHub 设置单列，文档记录 |
| 隔离探针≠实现 | S02–S04 探针已在临时副本验证 | Phase 0 一律另写随 HEAD 运行的正式测试 |

## 6　本稿决策与遗留

S06 不新增 TD 编号，只把既有决策落成计划。A01–A06 顺序、目标、文件、命令、验收已在上表给出；进入 Phase 0 即按 A01 逐项落地并逐项回执验收证据。三个专业名词沿用全库既有含义：原生 ID 十进制字符串、金额整数分、时间源精度各自保留。