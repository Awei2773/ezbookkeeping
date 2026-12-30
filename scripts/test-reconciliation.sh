#!/usr/bin/env bash
# ezBookkeeping 对账测试统一入口（Docker 原生）
# 用法:
#   ./scripts/test-reconciliation.sh doctor       # 环境体检
#   ./scripts/test-reconciliation.sh fast         # PR 快速集（合约 + 前端单测 + 关键双模式）
#   ./scripts/test-reconciliation.sh integration  # 数据库集成测试
#   ./scripts/test-reconciliation.sh e2e          # 双模式浏览器
#   ./scripts/test-reconciliation.sh all          # 全量
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE="docker compose -f docker-compose.test.yml"

GO_IMAGE="ezbookkeeping-test-go:local"
GO_BASE_IMAGE="golang:1.27.3-alpine3.24"
NODE_IMAGE="node:26.13.0-alpine3.24"

fail() { printf '\033[31m[FAIL]\033[0m %s\n' "$*"; }
ok()   { printf '\033[32m[ OK ]\033[0m %s\n' "$*"; }
warn() { printf '\033[33m[WARN]\033[0m %s\n' "$*"; }

have_image() { docker image inspect "$1" >/dev/null 2>&1; }

doctor() {
    local status=0
    echo "== ezBookkeeping 对账测试环境体检 =="

    if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
        ok "docker $(docker --version | awk '{print $3}' | tr -d ',') 可用"
    else
        fail "docker 不可用（本套测试基础设施全部跑在 Docker 内）"; status=1
    fi

    if docker compose version >/dev/null 2>&1; then
        ok "docker compose 可用（$(docker compose version | awk '{print $4}' | tr -d ',')）"
    else
        fail "docker compose 不可用"; status=1
    fi

    for img in "$GO_BASE_IMAGE" "$NODE_IMAGE"; do
        if have_image "$img"; then ok "基础镜像在位: $img"; else warn "基础镜像缺失，将按需拉取: $img"; fi
    done

    # 固化 Go 测试镜像（含 gcc/CGO），首次构建，之后复用
    if [ "$status" -eq 0 ]; then
        if have_image "$GO_IMAGE"; then
            ok "Go 测试镜像在位: $GO_IMAGE"
        else
            echo "构建 Go 测试镜像 $GO_IMAGE ..."
            if docker build -q -f docker/Dockerfile.test-go -t "$GO_IMAGE" . >/dev/null 2>&1; then
                ok "已构建 $GO_IMAGE"
            else
                fail "构建 $GO_IMAGE 失败"; status=1
            fi
        fi
    fi

    if [ "$status" -eq 0 ]; then
        echo "== 容器内工具链 =="
        go_ver=$(docker run --rm "$GO_IMAGE" go version 2>/dev/null) && ok "$go_ver" || { fail "容器内 go 不可用"; status=1; }
        cgo=$(docker run --rm "$GO_IMAGE" go env CGO_ENABLED 2>/dev/null)
        [ "$cgo" = "1" ] && ok "CGO=1（gcc 就绪，可编译 sqlite3）" || { fail "CGO 未启用（gcc 缺失）"; status=1; }
        gcc_ver=$(docker run --rm "$GO_IMAGE" gcc --version 2>/dev/null | head -1) && ok "$gcc_ver"
        node_ver=$(docker run --rm "$NODE_IMAGE" node -v 2>/dev/null) && ok "node $node_ver" || { fail "容器内 node 不可用"; status=1; }
    fi

    echo "-- 延迟项 --"
    if docker run --rm "$GO_IMAGE" sh -c 'command -v pdftotext >/dev/null' 2>/dev/null; then
        ok "Go 测试镜像内已包含 pdftotext（poppler-utils）"
    else
        fail "Go 测试镜像缺少 pdftotext，请重建镜像"; status=1
    fi
    warn "宿主机不安装 Go/gvm；版本由镜像锁定：Go 1.27.3、Node 26.13"

    echo "== 体检完成 =="
    if [ "$status" -eq 0 ]; then ok "环境就绪"; else fail "存在缺失项，见上"; fi
    return "$status"
}

go_test() {
    docker run --rm -v "$ROOT:/src" -v ezbookkeeping_gomod:/go/pkg/mod -w /src "$GO_IMAGE" \
        sh -c "cd /src && $1"
}

fast() {
    echo "== Go：对账核心与四源解析 =="
    go_test "go test ./pkg/reconciliation ./pkg/converters/reconciliation ./pkg/services -run 'TestParse|TestComputeCoverage|TestDecideGroup|TestBuildSourceKey|TestValidateFileRange|TestReconciliation' -count=1"
    echo "== 前端：类型检查与对账单测 =="
    if ! command -v npx >/dev/null 2>&1; then
        fail "本机缺少 Node/npx，无法运行前端类型检查和 Vitest"; return 1
    fi
    NODE_OPTIONS=--max-old-space-size=3584 npx vue-tsc --noEmit
    npx vitest run src/lib/__tests__/reconciliation.test.ts src/lib/__tests__/reconciliationWorkspace.test.ts
}

integration() {
    echo "== Go：真实 SQLite 数据库集成测试（对账） =="
    go_test "go test ./pkg/reconciliation ./pkg/converters/reconciliation ./pkg/services -count=1"
}

e2e() {
    echo "== 真实后端 + 真实前端 Playwright 端到端验收 =="
    "$ROOT/scripts/e2e-reconciliation-real.sh"
}

all() {
    doctor
    fast
    integration
    e2e
}

case "${1:-}" in
    doctor) doctor ;;
    fast) fast ;;
    integration) integration ;;
    e2e) e2e ;;
    all) all ;;
    *) echo "用法: $0 {doctor|fast|integration|e2e|all}" >&2; exit 2 ;;
esac