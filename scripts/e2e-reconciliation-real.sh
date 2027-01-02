#!/usr/bin/env bash
# 真实后端 + 真实前端（Vite 代理）端到端验收。
# 后端由仓库 Docker Go 测试镜像构建并运行（含 poppler/pdftotext），前端用本机 Node/Vite。
# 用法：./scripts/e2e-reconciliation-real.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

GO_IMAGE="${GO_IMAGE:-ezbookkeeping-test-go:local}"
RUN_DIR="$ROOT/.tmp-reconciliation-e2e"
CONTAINER="rec-e2e-$$"
DATA_VOLUME="rec-e2e-data-$$"
VITE_PID=""
APP_PORT="${E2E_APP_PORT:-$(python3 - <<'PY'
import socket
s = socket.socket()
s.bind(('127.0.0.1', 0))
print(s.getsockname()[1])
s.close()
PY
)}"
BACKEND_PORT="${E2E_BACKEND_PORT:-$(python3 - <<'PY'
import socket
s = socket.socket()
s.bind(('127.0.0.1', 0))
print(s.getsockname()[1])
s.close()
PY
)}"

cleanup() {
    if [ -n "$VITE_PID" ]; then
        kill "$VITE_PID" 2>/dev/null || true
        wait "$VITE_PID" 2>/dev/null || true
    fi
    docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
    docker volume rm "$DATA_VOLUME" >/dev/null 2>&1 || true
    rm -rf "$RUN_DIR"
}
trap cleanup EXIT

if ! docker image inspect "$GO_IMAGE" >/dev/null 2>&1; then
    echo "[e2e] building $GO_IMAGE"
    docker build -q -f docker/Dockerfile.test-go -t "$GO_IMAGE" .
fi

rm -rf "$RUN_DIR"
mkdir -p "$RUN_DIR"
docker volume create "$DATA_VOLUME" >/dev/null
docker run --rm -v "$DATA_VOLUME:/data" "$GO_IMAGE" sh -c 'mkdir -p /data/log /data/storage' >/dev/null

python3 - "$ROOT" "$RUN_DIR" "$BACKEND_PORT" <<'PY'
import sys
from pathlib import Path
root, run_dir, port = sys.argv[1], sys.argv[2], sys.argv[3]
text = Path(root, 'conf', 'ezbookkeeping.ini').read_text()
text = text.replace('http_port = 8080', f'http_port = {port}')
text = text.replace('static_root_path = public', 'static_root_path = /src/public')
text = text.replace('db_path = data/ezbookkeeping.db', 'db_path = /data/ezbookkeeping.db')
text = text.replace('local_filesystem_path = storage/', 'local_filesystem_path = /data/storage')
text = text.replace('log_path = log/ezbookkeeping.log', 'log_path = /data/log/ezbookkeeping.log')
text = text.replace('secret_key =\n', 'secret_key = synthetic-e2e-secret-key-not-for-production\n', 1)
text = text.replace('enable_reconciliation = false', 'enable_reconciliation = true')
text = text.replace('enable_reconciliation_write = false', 'enable_reconciliation_write = true')
Path(run_dir, 'ezbookkeeping.ini').write_text(text)
PY

echo "[e2e] building backend binary"
docker run --rm -v "$ROOT:/src" -v ezbookkeeping_gomod:/go/pkg/mod -w /src "$GO_IMAGE" \
    sh -c "go build -o /src/.tmp-reconciliation-e2e/ezbookkeeping ."

echo "[e2e] starting backend on port $BACKEND_PORT"
docker run -d --name "$CONTAINER" --network host \
    -v "$ROOT:/src" -v "$DATA_VOLUME:/data" -w /src \
    -e EBK_WORK_DIR="/data" \
    "$GO_IMAGE" /src/.tmp-reconciliation-e2e/ezbookkeeping server run \
    --conf-path /src/.tmp-reconciliation-e2e/ezbookkeeping.ini >/dev/null

backend_ready=0
for _ in $(seq 1 120); do
    if curl -fsS -m 2 "http://127.0.0.1:$BACKEND_PORT/server_settings.js" >/dev/null 2>&1; then
        backend_ready=1
        break
    fi
    sleep 1
done
if [ "$backend_ready" != 1 ]; then
    echo "[e2e] backend did not become ready; container logs:" >&2
    docker logs "$CONTAINER" 2>&1 | tail -80 >&2 || true
    docker exec "$CONTAINER" tail -80 /data/log/ezbookkeeping.log >&2 2>/dev/null || true
    exit 1
fi

echo "[e2e] starting Vite real-backend dev server on port $APP_PORT"
REAL_API_TARGET="http://127.0.0.1:$BACKEND_PORT" REAL_APP_PORT="$APP_PORT" \
    npx vite --config vite.config.real.ts > "$RUN_DIR/vite.log" 2>&1 &
VITE_PID=$!

for _ in $(seq 1 120); do
    if curl -fsS -m 2 "http://127.0.0.1:$APP_PORT/desktop.html" >/dev/null 2>&1; then
        break
    fi
    sleep 1
done
curl -fsS -m 2 "http://127.0.0.1:$APP_PORT/desktop.html" >/dev/null

E2E_APP_URL="http://127.0.0.1:$APP_PORT" node tests/e2e/reconciliation-real.mjs
E2E_APP_URL="http://127.0.0.1:$APP_PORT" node tests/e2e/reconciliation-real-errors.mjs
E2E_APP_URL="http://127.0.0.1:$APP_PORT" node tests/e2e/reconciliation-review-center-layout.mjs
