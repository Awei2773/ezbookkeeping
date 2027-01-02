# 多源对账工作台接口契约（P1–P10）

> 状态：2026-12-26 已落地到前端与 `tests/mock/`，Go 正式实现待接。所有路径均在 `/api/v1/reconciliation` 下，沿用 `.json` 后缀和 `success/result`、`errorCode/errorMessage` 响应封装。金额单位为分，账户、事件、批次 ID 均为客户端不解析的字符串。

## 1. 约定

- 前端只调用本契约中的接口；不再存在 `workspace.json`、`workspace/preview.json`、`workspace/action.json` 等 mock 专用端点。
- 导入由“创建批次 → 上传任意本地文件 → 分析 → 预览 → 提交 → 进度/重试”组成。上传使用 `multipart/form-data`，文件内容不进入 JSON。
- 所有写操作由服务端决定结果；客户端提交选择后只根据服务端回读刷新，不能自行推导账本。
- 读模型按页面拆分，但都返回同一账本的服务端计算结果。后续接 Go 时只需实现同一批接口，前端不需要区分 mock 与真实模式。
- 工作台当前期间（`period`）只是查看月份，不决定导入范围。导入不再要求提前选择月份；文件解析出的流水范围在预览中展示，操作者可逐文件修改，确认入账时随 `fileRanges` 提交。待核中心不再显示顶部的查看月份，未入账事件与金额差异按事件自身日期展示；仅“已入账，待分类”页签使用自己的月份筛选。
- 工作台只读接口支持 `?period=YYYY-MM` 查看任意历史月份，不传时使用服务端当前自然月；非法期间返回 400。`/stats.json` 还支持 `?start_period=YYYY-MM&end_period=YYYY-MM` 汇总闭区间（只传一端时等同于当月），或 `?period=YYYY-MM` 查看单月；`start_period` 晚于 `end_period` 返回 400。
- 错误响应的 HTTP 状态和 `errorCode` 沿用项目约定：400 输入错误、404 资源不可见、409 版本/请求号冲突、500 服务异常。

## 2. 读接口

| 路径 | 结果 | 用途 |
|---|---|---|
| `GET /meta.json` | `{ period, year, month, accounts, products }` | 工作台元数据、账户列表 |
| `GET /overview.json` | `{ home: { assets, todoCount }, pending }` | 保留兼容；工作台不再提供账本概览页面 |
| `GET /rows.json` | `{ rows }` | 投资页所需交易行（含来源、批次、渠道、核对状态） |
| `GET /transactions/evidence.json?transaction_id=` | `{ evidence }` | 原生交易详情展示关联的多源批次、来源、核对状态和关联交易 |
| `GET /coverage.json` | `{ coverage }` | P7 账户×日期覆盖与缺口 |
| `GET /review.json` | `{ review: { conflict, todo, uncategorized } }` | P3 待核中心 |
| `GET /accounts.json` | `{ accounts }` | 投资页所需账户数据；工作台不再提供账户列表页面 |
| `GET /statements.json` | `{ statement }` | P5/P6 对账单、期初推算、历史 |
| `GET /stats.json` | `{ stats }` | 保留兼容；工作台不再提供统计分析页面 |
| `GET /batches.json` | `{ batches }` | P10 批次历史、保护项 |
| `GET /invest.json` | `{ invest }` | P9 投资、估值、定投、分配 |
| `GET /settings.json` | `{ settings }` | P8 导入配置：来源到账户映射；规则和业务配置后续提供 |

读接口无副作用；操作后客户端重新读取相应页面所需模型。

工作台导航只保留多源导入、待核、对账、导入批次、导入配置和投资。账本概览、交易、账户、统计统一使用原生页面；从工作台进入原生交易列表时可按账户和期间带入筛选条件。

## 3. 导入与提交

| 方法 | 路径 | 请求 | 结果 |
|---|---|---|---|
| POST | `/batches/create.json` | `{}` | `{ batchId }` |
| POST | `/batches/upload.json` | multipart：`batchId`、`fileId`、`kind`、`file`；可选 `name`、`size` | `{ batchId, fileId }` |
| POST | `/batches/analyze.json` | `{ batchId, fileIds, accountIds }` | `{ batchId, jobId, batchRev }` |
| GET | `/batches/preview.json?batchId=&previewRev=` | — | `PreviewResult`：`sourceCount`、`counts`、`files`（含 `rangeStart`/`rangeEnd`）、`events`、`coverage`、`summary` |
| POST | `/batches/commit.json` | `{ requestId, batchId, previewRev, eventIds, fileRanges? }`；`fileRanges` 为 `[{ fileId, start, end }]` | `Command`：逐事件状态、交易 ID、失败/待前置/过期原因 |
| GET | `/batches/progress.json` | `requestId` 或 `commandId`，恰好一个 | 同一 `Command` |
| POST | `/batches/retry.json` | `{ requestId, commandId, eventIds }` | 新的 `Command`；成功项 reused，失败项重试 |

`files[].status` 为 `ok` 或 `error`；错误文件单独列出，不参与匹配，仍允许其他文件提交，并可按原 `fileId` 重新上传后重算。`events[].group` 固定为 `new`、`merge`、`question`、`ignore`。`files[].rangeStart`/`rangeEnd` 是解析得到的流水范围，预览页以日期输入框展示并可修改；`fileRanges` 一并提交操作者确认后的值，服务端按 `YYYY-MM-DD` 和开始不晚于结束校验。

mock 对任意上传文件都不解析内容：从项目内 `tests/mock/reconciliation-demo.json` 读取示例文件角色和事件数据；按 `kind`（未传时按文件名/扩展名推断）依次占用该来源的示例角色，从而生成与示例账单相同的预览。文件名为“缺页”或“不完整”时模拟解析失败并返回页级错误位置。上传超过该来源角色数量时作为重复文件展示，不重复入账。预览中的流水范围来自该 JSON，任意上传文件都按 JSON 回显。JSON 中的示例事件仍是现有 8 条样例，文件角色的 `rangeStart`/`rangeEnd` 可直接展示跨年范围；`coverageStartDay`/`coverageEndDay` 仅用于 mock 的账户×月覆盖与期初演练。

mock 服务的 `server_settings.js` 额外返回 `m:1`。前端仅在检测到 `m:1` 时，上传同一 multipart 端点但用同名的 1 字节占位文件代替原始大文件，避免把手机选中的 12MB 照片整份传回 mock 宿主；文件选择、来源类型、进度、失败与重试流程不变。真实后端不返回 `m:1`，前端始终上传原始文件。

## 4. 待核与分类

| 方法 | 路径 | 请求 | 结果/影响 |
|---|---|---|---|
| POST | `/events/resolve.json` | `{ eventId?, eventIndex?, action }`，`action` 为 `fix`、`keep`、`resume`、`retry` | 金额差异裁决、待入账事件确认/重试 |
| GET | `/review/detail.json?eventId=` | — | 待核事件详情：事件字段、来源与账户、账单文件、候选原交易/平台订单、投资账户选项、出资分项与可用动作 |
| POST | `/review/decide.json` | `{ requestId, eventId, action, candidateId?, accountId?, components? }`；`action` 为 `merge`、`independent`、`transfer`、`hold`、`unhold` | 存疑事件裁决：合并到候选、独立入账、投资转账入账、暂挂/取消暂挂；服务端重新校验候选、账户和分量后写入账本 |
| POST | `/review/retry.json` | `{}` | 重试全部失败事件 |
| POST | `/transactions/category.json` | `{ transactionIds, category, saveRule?, ruleMerchant? }` | 更新分类；`saveRule` 时新增商户规则 |

待核列表中的 `todo[]` 包含 `kind`（`question`/`deferred`/`reopened`）、`reasonKey`、来源与账户、金额、事件日期、批次、`held` 等字段。存疑事件未裁决前不会写入原生交易；`hold` 只把事件标记为已暂挂并保留在待核队列，`unhold` 可恢复。`/events/resolve.json` 的 `fix/keep` 仅适用于金额差异，不能再用于静默清除存疑事件。

## 5. 对账单与期初

| 方法 | 路径 | 请求 | 结果 |
|---|---|---|---|
| POST | `/anchors.json` | `{ accountId, period, amount }` | 保存期末凭证；金额校验失败返回 400 |
| POST | `/statements/opening-preview.json` | `{ accountId, period }` | `{ previewVersion, base, suggestion, calc, cut, gaps, anchor, end, current, affectedRows }`；缺覆盖/缺凭证/被阻断时返回 400 |
| POST | `/statements/opening-confirm.json` | `{ requestId, accountId, period, previewVersion, baseline, reason? }` | 确认设置/替换期初；`previewVersion` 过期返回 409 |

先预览、再确认。确认成功后重新读取对账单和账户当前值；期初变更不计入收支。

## 6. 批次撤销

| 方法 | 路径 | 请求 | 结果 |
|---|---|---|---|
| POST | `/batches/undo-preview.json` | `{ batchSeq }` | `{ events: [{ eventId, index, name, protect }], removable, protectedCount }` |
| POST | `/batches/undo.json` | `{ requestId, batchSeq, eventIds }` | 撤销选中的可执行事件；保护项、缺失原单的退款等返回 409 |
| POST | `/batches/reopen.json` | `{ requestId, batchSeq }` | 将撤销项放回待处理，不自动复活 |

## 7. 投资与设置

| 方法 | 路径 | 请求 | 影响 |
|---|---|---|---|
| POST | `/invest/valuations.json` | `{ values: (string \| null)[] }` | 保存估值快照（金额元，最多两位小数） |
| POST | `/invest/plans.json` | `{ mode: 'change' \| 'add', product?, amount, frequency }` | 修改或新增定投计划 |
| POST | `/invest/plans/note.json` | `{ note }` | 修改计划说明 |
| POST | `/invest/allocations.json` | `{ alloc: number[] }` 或 `{ index, target }` | 批量或单项补投分配，超额返回 400 |
| POST | `/settings/binding.json` | `{}` | 确认第三方存管绑定 |
| POST | `/settings/rules/remove.json` | `{ merchant }` | 停用商户规则 |
| POST | `/settings/suggestion.json` | `{ off: boolean }` | 切换建议开关 |

## 8. 原生页面回读

导入提交后，mock 同时把当前账本投影到原生接口，供原生交易、账户和对账单页面回读：

- `GET /api/v1/transactions/list.json`、`list/by_month.json`、`list/all.json`、`get.json`：返回当前账本投影（手工记录、已提交事件、期后已知消费）。交易 ID 为 `9001`–`9009`，分类、账户、金额、来源与对账账本一致。
- `GET /api/v1/accounts/list.json`、`get.json`：账户余额由同一账本重算。
- `GET /api/v1/transactions/amounts.json`：按请求中的日期范围汇总当月/本周/本年等收支。金额字段为“分”的十进制字符串，转账不计入；退款冲减支出。导入并修正书店差异后，当前月支出为 185.00 元。
- `GET /api/v1/transactions/reconciliation_statements.json?account_id=&start_time=&end_time=`：按账户/时间范围返回流水、期初/期末余额和流入/流出合计。

原生分类统计、趋势和资产曲线接口仍未投影（当前返回空数组）；首页本月收支和交易/账户/对账单已可回读。mock 的状态全在内存里，重启后复位；不提供界面重置入口，也不提供对正式 API 暴露的重置/故障注入参数。
