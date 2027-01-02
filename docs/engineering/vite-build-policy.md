# Vite 打包规范

本规范约束本仓库后续开发中的 Vite 打包行为，避免默认生产构建再次导致共享主机内存耗尽。
项目级硬约束摘要见根目录 [AGENTS.md](../../AGENTS.md)。

## 背景

2026-12-31 在一台 8GB 内存的共享主机上，默认生产构建（Terser 压缩大型 chunk、PWA、
`vue-tsc` 检查）的单次 Vite 构建进程峰值内存超过 5GiB，与 DSH、t3 code、Docker 容器等
常驻负载叠加后耗尽物理内存和 4GB swap，触发全局 OOM，导致 NAS 控制面响应超时。

轻量构建方式（`--minify false` 并限制 Node 堆和进程内存）可以完成测试打包，但产物不能
替代正式发布构建。

## 分类

| 级别 | 默认 | 用途 | 配置/命令 | 输出 |
|---|---|---|---|---|
| 测试级 | 是 | 本地验证、审查、功能测试 | `npm run build` / `npm run build:test` | `dist-test/` |
| 正式级 | 否，必须显式授权 | 发布、交付、镜像打包 | `npm run build:release -- --confirm-release` | `dist/` |

### 授权规则

- 只有开发者明确要求“正式打包 / 发布构建 / release build”才允许执行正式级构建。
- 模糊表述一律按测试级处理；执行者不得自行推断。
- 正式构建前必须确认分支/commit、命令、输出目录、资源限制及是否影响 `dist/`。
- 一次授权只对当前任务有效，不自动延续。

## 测试级构建

```sh
npm run build:test
# 等价
npm run build
```

行为：

- 使用 `vite.config.test.ts`；
- 关闭 Terser 压缩（`minify: false`）；
- 关闭 PWA 和构建内类型检查插件；
- 输出到 `dist-test/`，设置 `emptyOutDir`，不会覆盖 `dist/`；
- 通过 `systemd-run --user --scope` 设置内存硬限制；
- 默认限制：`MemoryMax=4G`、`MemorySwapMax=512M`；
- 默认 Node 堆上限：`NODE_OPTIONS=--max-old-space-size=3072`。

测试级构建不包含完整的类型检查、PWA、压缩链路，因此使用前/后仍须单独执行：

```sh
npx vue-tsc --noEmit
npm run test
```

## 正式级构建

```sh
npm run build:release -- --confirm-release
```

行为：

- 使用默认 `vite.config.ts`；
- 保留 Terser 压缩、PWA 和 `vite-plugin-checker` 的 `vueTsc` 检查；
- 输出到 `dist/`；
- 缺少 `--confirm-release` 时直接拒绝执行；
- 默认限制：`MemoryMax=7G`、`MemorySwapMax=1G`；
- 在非 CI、非容器且非显式豁免的共享主机上，要求 `MemTotal >= 16GB`。

正式级构建完成后必须验证产物并记录：

- 分支和 commit；
- 实际命令；
- 输出目录；
- 构建结果和关键验证结果。

## 资源与并发约束

- `8GB` 内存的共享主机只允许测试级打包，禁止正式打包。
- 正式打包只能在 CI、隔离主机或至少 16GB 且无重负载的机器上执行。
- 构建期间禁止同时运行 Vite dev server、E2E、`vue-tsc` 或第二个构建。
- `NODE_OPTIONS` 只能作为辅助，不能替代 cgroup/容器内存硬限制。
- 构建因 OOM 或 cgroup 限制被杀后，不得自动重试全量构建或自行提高内存上限，必须报告
  原因并等待确认。

### 资源限制实现

构建脚本优先使用：

```sh
systemd-run --user --scope -p MemoryMax=... -p MemorySwapMax=...
```

在无法使用 systemd 用户会话时：

- 在 CI 或容器环境（`CI=true`、`/.dockerenv`、`/run/.containerenv`）中，脚本会警告并
  依赖运行环境提供内存边界；
- 在其他共享主机上默认拒绝运行；
- 仅在隔离/CI 环境中经开发者明确同意后，可设置
  `EZBOOKKEEPING_ALLOW_UNLIMITED_BUILD=1` 绕过 cgroup 检查；
- 正式构建在隔离主机上可通过 `EZBOOKKEEPING_ALLOW_SMALL_HOST_BUILD=1` 显式豁免
  16GB 主机内存检查，共享 NAS 上禁止使用该豁免。

脚本支持环境变量调整资源上限（只能由明确授权的人调整）：

- `TEST_BUILD_MEMORY_MAX`，默认 `4G`；
- `TEST_BUILD_MEMORY_SWAP_MAX`，默认 `512M`；
- `TEST_BUILD_NODE_MAX_OLD_SPACE_MB`，默认 `3072`；
- `RELEASE_BUILD_MEMORY_MAX`，默认 `7G`；
- `RELEASE_BUILD_MEMORY_SWAP_MAX`，默认 `1G`。

## 产物与目录

- `dist/`：仅正式构建写入，可作为部署/发布源；
- `dist-test/`：仅测试构建写入，不得部署、复制到 `dist/` 或作为发布包；
- 构建产物不提交到 Git；两者均应被 `.gitignore` 忽略。

## 上游打包链路

`build.sh`、`build.bat`、`build.ps1` 以及 Dockerfile 中的前端构建属于正式打包链路，
内部调用 `npm run build:release -- --confirm-release`。在共享主机上，执行这些脚本前同样
需要开发者明确授权。

## 禁止事项

- 禁止直接运行 `npx vite build` 绕过受控脚本；
- 禁止把测试级产物当作正式产物；
- 禁止在 8GB 共享主机上执行正式构建；
- 禁止在构建进行时并发执行其他重任务；
- 禁止未经批准修改压缩、PWA、类型检查、`treeshake`、`manualChunks` 或打包脚本。
