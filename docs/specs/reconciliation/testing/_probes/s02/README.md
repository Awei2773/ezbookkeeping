# 多源对账 Mock 独立验证包

使用 Linux x86_64、Node 24、npm 11。在解压目录运行下列命令。安装依赖需访问 npm，浏览器脚本使用随依赖提供的无头 Chromium 和本机回环地址 5179 端口。仅在隔离测试环境运行。

```bash
npm ci --ignore-scripts --no-audit --no-fund
npm test
npm run test:browser
node negative.mjs
```

前两组测试各使用一份新的状态，输出 Node PASS 21、Chromium PASS 21。负向对照在临时副本中将退款后应有的卡余额调高一分，测试捕获预期错误时输出 Negative control PASS。未使用真实账单、服务账号或 Go 数据库。

- input.json 是声明式事件脚本。银行卡和零钱分别支出 5000、2500 分。基金转账占两个底层 ID。退款增加卡余额 2000 分。
- expected.json 是固定检查点，数组按银行卡、零钱、基金本金、净消费、已写入底层行数排列。前四项均以分为单位。
- handlers.mjs 只模拟提交和进度查询，990xxx 是局部占位错误码。测试使用已知事件和单用户上下文，复用业务身份时返回 succeeded 和 reused=true。为简化独立演练，失败重试以新提交命令仅选择失败项，正式接口使用 batches/retry。模拟直接返回终态，未构造真实异步任务。
- suite.mjs 包含两个运行环境共享的断言。第二个场景隔离前一个场景。金额检查读取测试内部快照，不能替代正式原生接口回读。
- cases.json 是 33 项验收场景的规划目录。它不是执行结果，仅部分行为有上述验证。index.html 为自动化入口，不是交互原型。浏览器运行时自动生成本地 worker。
