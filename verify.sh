#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MYSQL_PORT="${MYSQL_PORT:-3306}"
export MYSQL_ADMIN_DSN="${MYSQL_ADMIN_DSN:-root:root_pass@tcp(127.0.0.1:${MYSQL_PORT})/?parseTime=true&loc=UTC&charset=utf8mb4}"

echo "==> [1/3] Ensuring MySQL 8.0 is running..."
(cd "$ROOT_DIR" && docker compose up -d)
for i in $(seq 1 45); do
  HEALTH="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' cert-admin-mysql 2>/dev/null || echo "unknown")"
  if [[ "$HEALTH" == "healthy" ]]; then
    if nc -z 127.0.0.1 "$MYSQL_PORT" >/dev/null 2>&1; then
      break
    fi
    if [[ -S "${HOME}/.colima/_lima/colima/ssh.sock" ]]; then
      ssh -S "${HOME}/.colima/_lima/colima/ssh.sock" -O forward -L "127.0.0.1:${MYSQL_PORT}:127.0.0.1:${MYSQL_PORT}" 127.0.0.1 >/dev/null 2>&1 || true
    fi
  fi
  if [[ "$i" -eq 45 ]]; then
    echo "ERROR: MySQL did not become reachable on 127.0.0.1:${MYSQL_PORT}." >&2
    exit 1
  fi
  sleep 1
done

echo "==> [2/3] Running Backend A1-A7 Integration Tests (Go + real MySQL, with -race)..."
(
  cd "$ROOT_DIR/backend"
  go vet ./...
  go test -v -race -timeout 180s ./...
)

echo "==> [3/3] Running Frontend Unit/Component Tests & Production Build..."
(
  cd "$ROOT_DIR/frontend"
  if [[ ! -d node_modules ]]; then
    npm ci
  fi
  npm test
  npm run build
)

echo ""
echo "✅ All backend (A1-A7) and frontend verifications passed!"
