#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
cd "$ROOT_DIR"

CONFIRMED=0
for arg in "$@"; do
    case "$arg" in
        --confirm-release)
            CONFIRMED=1
            ;;
        -h|--help)
            echo "用法: npm run build:release -- --confirm-release"
            exit 0
            ;;
        *)
            echo "ERROR: 未知参数: $arg" >&2
            exit 2
            ;;
    esac
done

if [ "$CONFIRMED" -ne 1 ]; then
    echo "ERROR: 正式打包必须由开发者明确授权，并显式传入 --confirm-release。" >&2
    echo "       未授权时请使用 npm run build:test。" >&2
    exit 2
fi

VITE_BIN="$ROOT_DIR/node_modules/.bin/vite"
if [ ! -x "$VITE_BIN" ]; then
    echo "ERROR: 未找到 Vite，请先在项目根目录执行 npm install。" >&2
    exit 1
fi

if [ "${CI:-}" != "true" ] && [ ! -f /.dockerenv ] && [ ! -f /run/.containerenv ] && \
   [ "${EZBOOKKEEPING_ALLOW_SMALL_HOST_BUILD:-0}" != "1" ]; then
    MEM_TOTAL_KB=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo 2>/dev/null || echo 0)
    if [ "${MEM_TOTAL_KB:-0}" -lt 15000000 ]; then
        echo "ERROR: 正式打包要求共享主机至少 16GB 内存（当前 MemTotal=${MEM_TOTAL_KB:-0} kB）。" >&2
        echo "       请改用 CI、隔离主机，或在隔离主机上经明确批准后设置 EZBOOKKEEPING_ALLOW_SMALL_HOST_BUILD=1。" >&2
        exit 1
    fi
fi

MEMORY_MAX=${RELEASE_BUILD_MEMORY_MAX:-7G}
MEMORY_SWAP_MAX=${RELEASE_BUILD_MEMORY_SWAP_MAX:-1G}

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

BRANCH=$(git -C "$ROOT_DIR" branch --show-current 2>/dev/null || true)
COMMIT=$(git -C "$ROOT_DIR" rev-parse --short HEAD 2>/dev/null || true)

echo "============================================================"
echo "正式级构建（已显式确认）"
echo "  branch : ${BRANCH:-unknown}"
echo "  commit : ${COMMIT:-unknown}"
echo "  config : vite.config.ts (Terser + PWA + Checker/vueTsc)"
echo "  output : $ROOT_DIR/dist"
echo "  memory : MemoryMax=$MEMORY_MAX, MemorySwapMax=$MEMORY_SWAP_MAX"
echo "============================================================"

run_guarded env NODE_ENV=production "$VITE_BIN" build --config "$ROOT_DIR/vite.config.ts"
