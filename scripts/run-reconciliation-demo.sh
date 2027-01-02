#!/usr/bin/env bash
# 启动对账演示（全部在 Docker 内）：
#   mock     容器：server_settings + 应用外壳 + 对账 API（端口 8787）
#   app-mock 容器：真实 App 的 mock 模式 vite（端口 5173，/api 转发到 mock）
# 说明：vite 8.3.5 的 rolldown 在本机会在预构建卡死，已降到 vite 7（esbuild/rollup）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

docker compose -f docker-compose.test.yml up -d --force-recreate mock app-mock
echo "mock      -> http://127.0.0.1:8787"
echo "app-mock  -> http://<宿主机IP>:5173/desktop.html"
echo "演示账号：任意用户名/密码（mock 不校验）"