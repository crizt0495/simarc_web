#!/usr/bin/env bash
# set-vercel-env.sh — isi Environment Variables di project Vercel
# dari berkas .env di akar proyek.
# Prasyarat: `vercel login` sudah jalan di mesin ini.
set -euo pipefail

cd "$(dirname "$0")/.."

# Muat nilai dari .env (tanpa menampilkan nilainya).
set -a
# shellcheck disable=SC1091
source .env
set +a

VARS=(
  DATABASE_URL
  DB_HOST DB_PORT DB_DATABASE DB_USERNAME DB_PASSWORD DB_TLS
  SESSION_KEY
  DIGITAL_STORAGE
  DIGITAL_S3_ENDPOINT DIGITAL_S3_REGION DIGITAL_S3_BUCKET
  DIGITAL_S3_ACCESS_KEY DIGITAL_S3_SECRET_KEY
  DIGITAL_S3_PREFIX DIGITAL_S3_PATH_STYLE
)

for v in "${VARS[@]}"; do
  val="${!v:-}"
  if [ -z "$val" ]; then
    echo "SKIP $v (kosong di .env)"
    continue
  fi
  echo "Setting $v (production, preview)..."
  vercel env add "$v" production,preview --value "$val" --force >/dev/null
done

echo "Selesai. Jalankan 'vercel --prod' (atau tunggu auto-redeploy) untuk memakai variabel baru."
