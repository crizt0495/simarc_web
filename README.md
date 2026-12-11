# SIMARC — Versi Website (Vercel)

Aplikasi website SIMARC untuk hosting di Vercel. Backend Go (entrypoint
`main.go`, tanpa build tag Wails) + frontend Vite, di-deploy melalui
Vercel Services (backend `/api/*`, frontend sisanya).

- **Database** : TiDB Cloud (MySQL-compatible). Tidak ada fallback lokal.
- **Berkas digital** : object storage S3-compatible (presigned URL).
- **OCR** : `tesseract.js` di browser; cadangan server `ExtractOcrData`.
- **Backup/restore & CSV** : berbasis teks (tanpa dialog OS).

## Cara deploy

1. `vercel login && vercel link && vercel --prod`
2. Isi Environment Variables (lihat `DEPLOY-VERCEL.md`): `DATABASE_URL`,
   `SESSION_KEY`, `DIGITAL_STORAGE=s3` + `DIGITAL_S3_*`.
3. Pastikan CORS bucket mengizinkan domain Vercel (PUT/GET, header content-type).

Panduan lengkap: `DEPLOY-VERCEL.md`.

## Build lokal

```bash
bash build-web.sh          # verifikasi + build frontend + biner web
PORT=8099 dist/simarc-web # jalankan server; buka http://127.0.0.1:8099
```

## Uji cepat

```bash
go test ./...
```
