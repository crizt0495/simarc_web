#!/usr/bin/env bash
set -euo pipefail

# build-web.sh — verifikasi & build versi website SIMARC (proyek web).
#
# Menghasilkan:
#   frontend/dist/        bundle SPA (dipakai Vercel & server lokal)
#   dist/simarc-web       biner server web (entrypoint main.go web)
#
# Menjalankan server lokal:
#   PORT=8099 dist/simarc-web
#   lalu buka http://127.0.0.1:8099
# ─────────────────────────────────────────────────────────────────

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

echo "=== 1. Type check & build frontend ==="
(
  cd frontend
  npm ci --silent
  npx tsc --noEmit
  npm run build
)

echo "=== 2. Vet & build server web ==="
go vet ./...
mkdir -p dist
go build -o dist/simarc-web .

echo
echo "SELESAI"
echo "  Biner web : $ROOT/dist/simarc-web"
echo "  Frontend  : $ROOT/frontend/dist"
echo "  Jalankan  : PORT=8099 \"$ROOT/dist/simarc-web\""
