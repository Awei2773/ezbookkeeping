# S03 最小契约验证

在 Linux、Node 24、Go 1.27.3 下验证。安装需要 npm 仓库或已缓存依赖。Go 程序仅使用标准库。请在解压后的目录执行。

```bash
npm ci --ignore-scripts --no-audit --no-fund
npm run types
npm test
```

npm run types 依据 reconciliation.openapi.yaml 重建 generated.d.ts。npm test 先启动 MSW Node 拦截器，关闭后编译独立 Go 测试路由，在本地随机端口回放相同请求并逐项比较。两边分别输出 16 responses validated 和 7 mutations rejected，最后输出 PASS。脚本不访问部署服务器。

验证范围仅为固定数据 pay、early、cmd-a 及两笔交易。probe.go、mock.mjs 为独立测试替身，不是业务实现。演示使用固定登录标识 Bearer demo 与占位错误码。禁止将测试路由部署为生产服务。verify.mjs 同时检查接口结构和业务不变量。原生接口保留必要字段子集，正式前端继续使用现有类型。
