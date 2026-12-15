#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MYSQL_PORT="${MYSQL_PORT:-3306}"
PORT="${PORT:-8080}"
export MYSQL_DSN="${MYSQL_DSN:-cert_user:cert_pass@tcp(127.0.0.1:${MYSQL_PORT})/cert_admin?parseTime=true&loc=UTC&charset=utf8mb4}"

echo "==> [1/4] Starting MySQL 8.0 via Docker Compose..."
(cd "$ROOT_DIR" && docker compose up -d)

echo "==> [2/4] Waiting for MySQL to become healthy on 127.0.0.1:${MYSQL_PORT}..."
for i in $(seq 1 45); do
  HEALTH="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' cert-admin-mysql 2>/dev/null || echo "unknown")"
  if [[ "$HEALTH" == "healthy" ]]; then
    if nc -z 127.0.0.1 "$MYSQL_PORT" >/dev/null 2>&1; then
      echo "    MySQL is healthy and reachable on 127.0.0.1:${MYSQL_PORT}."
      break
    fi
    # Fallback for Colima macOS environments where automatic port-forward occasionally fails
    if [[ -S "${HOME}/.colima/_lima/colima/ssh.sock" ]]; then
      ssh -S "${HOME}/.colima/_lima/colima/ssh.sock" -O forward -L "127.0.0.1:${MYSQL_PORT}:127.0.0.1:${MYSQL_PORT}" 127.0.0.1 >/dev/null 2>&1 || true
    fi
  fi
  if [[ "$i" -eq 45 ]]; then
    echo "ERROR: MySQL did not become reachable on 127.0.0.1:${MYSQL_PORT} in time." >&2
    exit 1
  fi
  sleep 1
done

echo "==> [3/4] Installing & building Frontend (React + Vite + TypeScript)..."
(
  cd "$ROOT_DIR/frontend"
  if [[ ! -d node_modules ]]; then
    npm ci
  fi
  npm run build
)

echo "==> [4/4] Building & starting Go backend (serving API + Frontend at http://localhost:${PORT})..."
echo "    Actor tokens:"
echo "      East (Australia/Sydney) : X-Actor-Token: east-alice-token (alice@east.test)"
echo "      West (Australia/Perth)  : X-Actor-Token: west-bob-token   (bob@west.test)"
echo ""
cd "$ROOT_DIR/backend"
go mod download
export STATIC_DIR="$ROOT_DIR/frontend/dist"
export PORT
exec go run ./cmd/server
