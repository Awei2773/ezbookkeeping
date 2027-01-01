#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
cd "$ROOT_DIR"

if [ "$#" -ne 0 ]; then
    echo "ERROR: build:test 不接受额外参数。" >&2
    exit 2
fi

VITE_BIN="$ROOT_DIR/node_modules/.bin/vite"
if [ ! -x "$VITE_BIN" ]; then
    echo "ERROR: 未找到 Vite，请先在项目根目录执行 npm install。" >&2
    exit 1
fi

MEMORY_MAX=${TEST_BUILD_MEMORY_MAX:-4G}
MEMORY_SWAP_MAX=${TEST_BUILD_MEMORY_SWAP_MAX:-512M}
NODE_MAX_OLD_SPACE_MB=${TEST_BUILD_NODE_MAX_OLD_SPACE_MB:-3072}

run_guarded() {
    if command -v systemd-run >/dev/null 2>&1 && \
       systemd-run --user --scope -p MemoryMax="$MEMORY_MAX" -p MemorySwapMax="$MEMORY_SWAP_MAX" -- true >/dev/null 2>&1; then
        exec systemd-run --user --scope -p MemoryMax="$MEMORY_MAX" -p MemorySwapMax="$MEMORY_SWAP_MAX" -- "$@"
    fi

    if [ "${CI:-}" = "true" ] || [ -f /.dockerenv ] || [ -f /run/.containerenv ]; then
        echo "WARNING: systemd-run --user 不可用，当前为 CI/容器环境，依赖其提供内存边界。" >&2
        exec "$@"
    fi

    if [ "${EZBOOKKEEPING_ALLOW_UNLIMITED_BUILD:-0}" = "1" ]; then
        echo "WARNING: 已设置 EZBOOKKEEPING_ALLOW_UNLIMITED_BUILD=1，将无 cgroup 硬限制运行构建。" >&2
        exec "$@"
    fi

    echo "ERROR: 无法创建 systemd 用户 cgroup 内存限制。请在 systemd 用户会话中运行，或在受隔离的 CI/容器环境中经明确批准后设置 EZBOOKKEEPING_ALLOW_UNLIMITED_BUILD=1。" >&2
    exit 1
}

echo "============================================================"
echo "测试级构建（非正式发布产物）"
echo "  config : vite.config.test.ts (minify=false, PWA/Checker disabled)"
echo "  output : $ROOT_DIR/dist-test"
echo "  memory : MemoryMax=$MEMORY_MAX, MemorySwapMax=$MEMORY_SWAP_MAX"
echo "  node   : NODE_OPTIONS=--max-old-space-size=$NODE_MAX_OLD_SPACE_MB"
echo "============================================================"

run_guarded env NODE_ENV=production NODE_OPTIONS="--max-old-space-size=$NODE_MAX_OLD_SPACE_MB" "$VITE_BIN" build --config "$ROOT_DIR/vite.config.test.ts"
