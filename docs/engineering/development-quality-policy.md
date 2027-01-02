# 开发验收与质量门禁规范

本文是 [AGENTS.md](../../AGENTS.md) 的配套执行细则，适用于本项目的所有开发者和 AI agent。
Vite 构建相关约束仍以 [vite-build-policy.md](vite-build-policy.md) 为准。

## 1. 开发前：先写验收条件

### 1.1 必须明确的验收条件

每个开发任务开始前，先给出可验证的验收条件，至少包含：

- 目标与用户可见结果；
- 范围与非目标；
- 关键交互、边界和异常状态；
- 验证方式与命令；
- 涉及的全链路环境（测试服务地址、目标分支/worktree、测试数据）。

需求明确的小任务，将验收条件写入任务说明或测试注释后可直接开发。涉及以下变化时，必须先与用户对齐验收条件再改代码：

- UI 视觉、布局、交互口径变化；
- 范围变化或需要改动公共壳层/公共模块；
- 接口契约、数据结构、导入解析、入账/裁决逻辑变化；
- 不确定是否属于本次范围的需求。

### 1.2 验收条件模板

```markdown
## 验收条件

- [ ] 功能/交互：...
- [ ] 数据/边界：...
- [ ] UI：视口 ...；关键颜色/边框/字号/圆角/间距/滚动行为 ...；
      参考效果图 ...；需要覆盖的状态 ...
- [ ] 自动验证：列出命令与预期结果
- [ ] 不在范围内：...
```

### 1.3 UI 验收条件要求

UI 任务必须明确：

- 参考效果图或设计稿，以及验收视口（如 `1902×979`）和缩放；
- 关键数据状态和交互状态（默认、选中、无候选/有候选、可选项缺失/完整、空/错误态）；
- 关键视觉属性：颜色、边框、圆角、字号/字重、间距、阴影、滚动条和固定操作区；
- 页面内容区与全局壳层的边界，不得擅自扩展范围。

“看起来差不多”“样式参考图 2”不是可验证的验收条件。

## 2. 测试先行

1. 缺陷修复、功能开发和 UI 改动必须先补充或调整自动化测试，并先运行确认失败（Red），再实现到通过（Green）。
2. 纯文档、纯配置、设计稿等无法先写测试的任务，必须说明原因和替代验证方式。
3. 禁止删除、弱化、跳过验收断言来让测试通过；禁止只验证“页面能打开”或“元素存在”而忽略交互/视觉验收。
4. 测试数据应覆盖验收条件中的主要分支与数据相关状态，不能只用单一默认样例。无法由当前种子数据覆盖的状态，应在验收条件/测试说明中明确标为未覆盖项。
5. 新增测试必须可重复、隔离：使用独立测试账号/数据，不修改验收数据（例如 `s05tester`），完成后清理临时容器/临时文件；保留必要的测试产物路径和结果。

## 3. 完成前自动验证

开发完成前必须在当前目标 worktree 实际执行与改动相关的门禁；未执行的命令不得写成“通过”。命令和结果必须写入最终交付说明。

| 改动类型 | 最低门禁 |
|---|---|
| 文档/设计稿 | 检查文件与链接、渲染或截图；无需伪造代码测试结果 |
| 前端逻辑 | `NODE_OPTIONS=--max-old-space-size=3584 npx vue-tsc --noEmit`；修改文件 ESLint；相关 Vitest |
| 前端 UI/样式 | 上述前端门禁 + 受影响 Playwright E2E + 视觉基线对比（有确认效果图时强制） |
| 后端/接口/数据 | 相关 Go 单测与集成测试；涉及 API 契约时同步契约测试；全链路至少执行 `scripts/test-reconciliation.sh fast`，涉及数据库/解析/入账时加 `integration` |
| 全链路/最终验收 | `scripts/test-reconciliation.sh fast`；按影响范围执行 `integration` 和 `e2e`；必要修改前端构建时按 Vite 规则执行 `npm run build:test` |

补充说明：

- 构建命令、内存限制、`dist/` 与 `dist-test/` 使用规则严格遵循 [vite-build-policy.md](vite-build-policy.md)；
- 前端类型检查和 ESLint 不得用“CI 会跑”替代本次执行；
- 全量 `npx vitest run` 应保持通过（`vite.config.test.ts` 是构建配置，不是测试文件，已在 `vitest.config.ts` 中排除）；
- 测试脚本入口：
  - `./scripts/test-reconciliation.sh doctor|fast|integration|e2e|all`
  - `./scripts/e2e-reconciliation-real.sh`
  - `node tests/e2e/reconciliation-review-center-layout.mjs`

## 4. UI 自动化与截图回归

### 4.1 待核中心 UI 测试

`tests/e2e/reconciliation-review-center-layout.mjs` 使用真实后端 + 真实 Vite 前端，在固定视口 `1902×979`、固定种子数据下验证：

- 一屏高度、双栏独立滚动、滚动条显示/隐藏、操作栏固定；
- 默认首行、整行点击、无行内“详情”按钮、搜索筛选；
- 计算样式层面的颜色、边框、字号、圆角、阴影和关键布局；
- 账单凭证弹窗的结构、标题、字段、文件卡片、只读提示和关闭行为。
- 待核中心无时间筛选，待分类列表展示全期间交易和完整日期（`YYYY-MM-DD`）。
- 账户对账单和账单覆盖在标题行使用与统计分析页一致的时间选择器；菜单仅提供 `本月`、`上月`、`自定义月份`，并验证月份切换、自定义月份、刷新和旧顶部月份条移除。

执行方式：

```bash
E2E_APP_URL=http://127.0.0.1:18100 \
E2E_CHROMIUM_PATH=/path/to/chromium \
node tests/e2e/reconciliation-review-center-layout.mjs
```

浏览器路径探测规则：优先 `E2E_CHROMIUM_PATH` / `CHROMIUM_PATH`，其次 `chromium.executablePath()` 和系统常见 Chrome/Chromium 路径；CI 中通过 `npx playwright-core install --with-deps chromium` 准备浏览器。

该测试已接入 `scripts/e2e-reconciliation-real.sh`，因此 `.github/workflows/reconciliation.yml` 的真实后端 E2E 阶段会自动执行。

### 4.2 截图基线

- 基线目录：`tests/e2e/visual-baselines/review-center/`
- 已有基线：`review-center.png`（待核中心默认状态）、`review-evidence-dialog.png`（账单凭证弹窗状态）、`review-uncategorized.png`（全期间待分类状态），均以固定 E2E 种子数据和 1902×979 视口生成。
- 时间选择器基线目录：`tests/e2e/visual-baselines/reconciliation-period-selector/`，包含 `statement-period-title.png` 和 `coverage-period-title.png`。
- 生成/更新基线（只在用户确认视觉变更后执行）：

```bash
UPDATE_VISUAL_BASELINES=1 E2E_APP_URL=http://127.0.0.1:18100 \
E2E_CHROMIUM_PATH=/path/to/chromium \
node tests/e2e/reconciliation-review-center-layout.mjs
```

- 正常执行时必须对比基线；超过像素差异阈值则测试失败。失败时可保存实际截图用于人工排查，但**不得**通过直接更新基线来掩盖回归。
- 当前阈值：像素任一通道差值超过 16 记为差异像素；差异像素占比超过 1% 或截图尺寸不一致时失败。失败时实际截图保存到系统临时目录。
- 跨环境（字体、浏览器版本、OS）出现稳定差异时，必须在与 CI 一致的环境中重新生成基线，并记录变更原因。
- 简单文字/布局改动至少保留 computed-style + DOM 断言；有确认效果图的 UI 任务必须同时更新视觉基线。

## 5. 完成定义（DoD）与报告

最终交付说明必须包含：

1. **验收结果**：验收条件逐项是否满足，未满足项和原因；
2. **修改范围**：修改文件/模块、是否改动公共壳层或契约；
3. **自动验证**：实际执行的命令和结果（通过/失败/已知既有失败）；
4. **UI 证据**：截图路径、基线对比结果、仍存在的人工确认差异；
5. **提交与环境**：commit、测试服务地址（如已部署）和验收数据状态；
6. **剩余风险与未覆盖项**：已知限制、未覆盖状态、后续建议。

如果门禁失败，不得宣告完成；修复或明确报告阻塞，并等待确认。

## 6. CI 与质量基线

- `.github/workflows/reconciliation.yml` 运行对账相关 Go 测试、前端类型检查、相关 Vitest、OpenAPI 契约测试和真实后端 Playwright E2E；并安装 `fonts-noto-cjk` 以保持中文截图基线稳定；
- `scripts/e2e-reconciliation-real.sh` 现在包含待核中心 UI 回归脚本；
- `vitest.config.ts` 排除 `vite.config.test.ts`，避免把 Vite 测试级构建配置误识别为 Vitest 测试；
- 新增验收测试必须接入脚本/CI，否则不得视为完成；
- 当前规范先落在本次修复分支，后续通过合入方式同步到公共基线分支。
