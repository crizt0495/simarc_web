# Deploy SIMARC Versi Website ke Vercel

Dokumen ini menjelaskan cara menjalankan SIMARC sebagai website produksi.
Kode backend dan frontend sama dengan aplikasi desktop; build tag `web`
mengganti lapisan Wails dengan server HTTP biasa.

## Arsitektur

```
Browser ──► Vercel (satu domain)
              ├── /api/*  ──► layanan Go  (root: ".", build tag `web`)
              └── /*      ──► frontend Vite statis (root: "frontend/")
```

- **Frontend** `frontend/` (React + Vite) dibangun menjadi berkas statis.
- **Backend** `web_server.go` menyajikan:
  - `POST /api/login`, `POST /api/logout`
  - `POST /api/rpc` — dispatcher ke method `App` (daftar putih)
  - `GET  /api/digital/{id}` — berkas digital lokal (wajib sesi)
  - `GET  /api/health`
- **Sesi** disimpan pada cookie HttpOnly `simarc_session` bertanda tangan
  HMAC. TTL 12 jam, `Secure` aktif pada HTTPS.
- **Database** tetap **TiDB Cloud**. Tidak ada fallback SQLite/MySQL lokal.
- **Berkas digital** disimpan di object storage S3-compatible. Bila object
  storage belum dikonfigurasi, unggahan kecil memakai jalur base64 (batas
  body Vercel ±4,5 MB) dan tersimpan sementara di disk fungsi — **tidak
  persisten**. Untuk produksi, wajib isi kredensial S3.
- **OCR** di website berjalan di browser (`tesseract.js`) karena biner
  Tesseract tidak tersedia di runtime Vercel. Bila CDN tesseract tidak dapat
  diakses, server mencoba OCR sisi server sebagai cadangan.
- **Backup/restore & impor/ekspor CSV** memakai varian teks: berkas diunduh
  atau dipilih lewat browser, tanpa dialog OS.
- **Pengaturan & Integrasi** bersifat baca-saja pada website. Konfigurasi
  diubah melalui Environment Variables di dashboard Vercel.

## Prasyarat

1. Akun Vercel dan akses ke proyek.
2. Repositori GitHub terhubung ke Vercel **atau** Vercel CLI yang sudah login.
3. Database TiDB Cloud aktif dan dapat diakses dari internet.
4. Bucket S3-compatible (Backblaze B2, R2, MinIO, AWS S3, …) beserta
   kredensialnya untuk berkas digital.

## 1. Siapkan Environment Variables

Isi di **Project → Settings → Environment Variables** (Production dan
Preview). Jangan menaruh nilai rahasia di repositori.

| Variabel | Wajib | Keterangan |
| --- | --- | --- |
| `DATABASE_URL` | salah satu | DSN MySQL/TiDB lengkap, mis. `mysql://user:pass@host:4000/simarc?ssl-mode=REQUIRED`. Bila diisi, menimpa `DB_*`. |
| `DB_HOST` / `DB_PORT` | salah satu | Alternatif tanpa DSN. |
| `DB_DATABASE` / `DB_USERNAME` / `DB_PASSWORD` | salah satu | Kredensial TiDB. |
| `DB_TLS` | disarankan | `true`, `skip-verify`, atau `false`. TiDB Cloud umumnya butuh TLS. |
| `SESSION_KEY` | disarankan | Kunci acak panjang (min. 32 karakter) untuk menandatangani cookie sesi. Bila kosong, diturunkan dari kredensial DB. |
| `DIGITAL_STORAGE` | disarankan | `s3` untuk memaksa object storage. |
| `DIGITAL_S3_ENDPOINT` | untuk S3 | Endpoint S3-compatible. |
| `DIGITAL_S3_REGION` | untuk S3 | Region bucket. |
| `DIGITAL_S3_BUCKET` | untuk S3 | Nama bucket. |
| `DIGITAL_S3_ACCESS_KEY` | untuk S3 | Access key. |
| `DIGITAL_S3_SECRET_KEY` | untuk S3 | Secret key. |
| `DIGITAL_S3_PREFIX` | opsional | Folder dasar (default `simarc`). |
| `DIGITAL_S3_PATH_STYLE` | opsional | `true` untuk MinIO/penyedia yang memerlukan path-style. |
| `APP_NAME`, `APP_INSTITUTION`, `APP_INSTITUTION_SUB`, `APP_ADDRESS`, `APP_PHONE`, `APP_FAX`, `APP_EMAIL`, `APP_WEB` | opsional | Identitas instansi pada header & dokumen. |
| `APP_TIMEZONE` | opsional | Zona waktu, mis. `Asia/Jakarta`. |
| `SYNC_*` | opsional | Sinkronisasi antar-node seperti pada desktop. |

Daftar lengkap variabel ada di `.env.example`. Berkas `.env` **tidak**
diunggah ke Vercel (lihat `.vercelignore`).

### Cara otomatis

Jika `vercel` CLI sudah login, skrip berikut mengisi variabel dari berkas
`.env` di akar proyek ke project Vercel (environment Production dan
Preview):

```bash
bash scripts/set-vercel-env.sh
```

Skrip hanya membaca nilai dari `.env`; tidak menampilkan nilainya.

### CORS bucket untuk unggahan langsung

Frontend mengunggah berkas langsung ke object storage memakai presigned PUT.
Atur CORS pada bucket agar domain Vercel diizinkan:

- `AllowedOrigins`: domain produksi (dan domain preview bila diperlukan).
- `AllowedMethods`: `PUT`, `GET`, `HEAD`.
- `AllowedHeaders`: `content-type`.
- `ExposeHeaders`: `etag` (opsional).

Bila CORS belum diatur, unggahan kecil (≤4 MB) otomatis memakai jalur API
sebagai cadangan; berkas besar akan gagal dengan pesan yang jelas.

## 2. Konfigurasi Vercel

`vercel.json` sudah berisi dua layanan:

- `frontend` — root `frontend/`, framework Vite, SPA fallback ke `index.html`.
- `backend` — root `.`, framework Go, entrypoint `main.go`, dengan
  `buildCommand: go build -tags web -o server .` agar build memakai server web
  (bukan Wails).

Langkah deploy:

```bash
# Dari akar repositori
vercel login
vercel link                 # hubungkan ke proyek Vercel
vercel project update --framework services
vercel --prod
```

Atau hubungkan repositori GitHub ke proyek Vercel dan set
**Framework Preset = Services** pada Settings → Build and Deployment.
Setiap push ke `master` akan memicu deploy otomatis.

> Catatan: Services masih berstatus Beta di Vercel, tetapi tersedia pada semua
> paket. Bila akun tidak mendukung Services, alternatifnya deploy backend Go
> sebagai proyek Vercel terpisah dan arahkan `/api/*` frontend ke domain itu.

## 3. Verifikasi setelah deploy

1. Buka `https://<domain>/api/health` → harus mengembalikan
   `{"app":"SIMARC","db_ok":true,...}`.
2. Buka halaman utama → pencarian publik tampil dan data arsip TiDB muncul.
3. Login dengan akun yang ada (akun admin bawaan `admin` / `admin`, segera
   ganti password setelah login pertama).
4. Uji modul utama:
   - Dashboard, arsip, peminjaman, pemberkasan, pemusnahan, retensi.
   - Role & izin: buat role, atur izin, login sebagai user role tersebut.
   - Unggah berkas digital → buka berkas di tab baru.
   - Ekspor/impor CSV, backup/restore.
   - OCR gambar (berjalan di browser).
5. Pastikan berkas digital terbuka dari komputer lain tanpa konfigurasi
   tambahan (tautan presigned S3 atau `/api/digital/{id}`).

## 4. Uji lokal sebelum deploy

```bash
# Build frontend + biner web (juga memverifikasi build desktop)
scripts/build-web.sh

# Jalankan server web; frontend/dist disajikan langsung oleh server
PORT=8099 dist/simarc-web
# Buka http://127.0.0.1:8099
```

Server lokal membaca `.env` di akar proyek. Untuk meniru Vercel, jalankan
dengan environment variable eksplisit dan tanpa `.env`:

```bash
PORT=8099 DATABASE_URL='mysql://…' SESSION_KEY='…' DIGITAL_STORAGE=s3 … dist/simarc-web
```

Catatan `vercel dev`: Vercel menjalankan backend Go tanpa `buildCommand` saat
mode dev. Tambahkan `GOFLAGS='-tags=web'` agar build memakai server web:

```bash
GOFLAGS='-tags=web' vercel dev --local
```

Build Go pertama dapat memakan waktu lebih dari batas startup dev Vercel.
Untuk pengujian andal, gunakan `scripts/build-web.sh` lalu jalankan binernya.

## Perbedaan dengan aplikasi desktop

| Fitur | Desktop | Website |
| --- | --- | --- |
| Jendela & tombol minimize/close | Ada | Disembunyikan |
| Pembaruan otomatis (installer) | Ada | Tidak ditampilkan |
| Pengaturan/Integrasi | Dapat diubah dari UI | Baca-saja (Environment Variables) |
| Pilih berkas | Dialog OS | Input berkas browser |
| Backup/restore | Dialog simpan/buka | Unduh/pilih berkas |
| OCR | Tesseract lokal (server) | `tesseract.js` di browser |
| Berkas digital | Disk/S3 | S3 (disarankan) atau API sementara |

## Keamanan & batasan

- Jangan menaruh kredensial di repositori; gunakan Environment Variables.
- Semua method `App` yang dapat dipanggil browser dibatasi daftar putih
  `webAllowedMethods` di `web_server.go`. Method dialog OS, keluar aplikasi,
  pembaruan, dan ubah `.env` ditolak.
- Setiap permintaan membuat instance `App` baru dengan identitas sesi, sehingga
  tidak ada kebocoran pengguna antar permintaan serverless.
- Restore database memakai multi-statement; bergantung pada batas TiDB dan
  ukuran berkas. Untuk basis data besar, gunakan backup dari desktop.
- Unggahan tanpa object storage dibatasi ukuran body Vercel. Gunakan S3 untuk
  berkas besar.
