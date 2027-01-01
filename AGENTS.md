# 项目开发硬约束

本文件是项目级硬约束，适用于所有开发者和 AI agent。Vite 打包的详细说明见
[docs/engineering/vite-build-policy.md](docs/engineering/vite-build-policy.md)。

## Vite 打包规则

1. **默认测试级**：除非开发者在本轮任务中明确要求“正式打包 / 发布构建 / release build”，
   否则一律按测试级打包处理。“打个包”“build 一下”“构建看看”等模糊表述都是测试级，
   执行者不得自行推断。
2. **正式打包授权**：正式打包必须由开发者明确说明，并明确目标分支/commit、环境等信息。
   执行前须说明命令、输出目录、资源限制及是否影响 `dist/`；一次授权只对当前任务有效。
3. **统一入口**：
   - 测试级：`npm run build:test`（`npm run build` 同义），输出 `dist-test/`，不覆盖 `dist/`；
   - 正式级：`npm run build:release -- --confirm-release`，输出 `dist/`；缺少
     `--confirm-release` 时必须拒绝执行；
   - 禁止绕过 `scripts/build-test.sh` / `scripts/build-release.sh` 直接执行
     `npx vite build` 或等价的全量生产构建命令。
4. **测试级定义**：使用 `vite.config.test.ts`，默认关闭 Terser 压缩、PWA 和构建内
   `vue-tsc` 检查；不得作为发布产物。仍需单独执行 `npx vue-tsc --noEmit` 和相关测试。
5. **正式级定义**：使用默认 `vite.config.ts`，保留 Terser 压缩、PWA 和类型检查；必须完成
   构建后验证，并记录分支/commit、命令、输出路径和结果。
6. **严禁误用产物**：`dist-test/` 不得部署、不得复制覆盖 `dist/`、不得作为发布包或交付
   产物；`dist/` 只能由正式级构建写入。
7. **资源限制**：构建必须通过脚本的 cgroup 内存硬限制运行。8GB 内存的共享主机只允许
   测试级打包；正式打包只能在 CI、隔离主机或至少 16GB 且无重负载的机器上执行。
   禁止同时运行 Vite dev server、E2E、`vue-tsc` 或第二个构建。
8. **失败处理**：构建因 OOM 或 cgroup 限制被杀后，不得自动重试全量构建、不得擅自提高
   内存上限；必须报告原因并等待确认。
9. **配置冻结**：未经明确批准，不得修改 `minify`、Terser、PWA、`treeshake`、
   `manualChunks`、`vite.config.ts`、`vite.config.test.ts` 或打包脚本；修改后必须同时
   回归测试级和正式级。
10. **上游打包脚本**：`build.sh` / `build.bat` / `build.ps1` 以及 Dockerfile 中的前端构建
    属于正式打包链路；在共享主机上执行前同样需要开发者明确授权。
