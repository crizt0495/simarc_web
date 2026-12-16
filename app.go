package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/google/uuid"

	"arsippro/internal/config"
	"arsippro/internal/database"
	"arsippro/internal/models"
	"arsippro/internal/services"
	"arsippro/internal/updater"
)

// App holds the application state.
type App struct {
	ctx            context.Context
	currentUserID  string // set setelah Login() sukses; kosong = mode publik/viewer
	currentProfile map[string]interface{}

	// dbErr menyimpan pesan terakhir saat koneksi/migrasi database gagal.
	// Ditampilkan di antarmuka agar "data tidak muncul" punya penjelasan yang
	// bisa ditindaklanjuti alih-alih layar kosong tanpa pesan.
	dbErrMu sync.RWMutex
	dbErr   string
}

func (a *App) setDBErr(msg string) {
	a.dbErrMu.Lock()
	a.dbErr = msg
	a.dbErrMu.Unlock()
}

// GetDBError mengembalikan pesan galat database terakhir (kosong bila normal).
func (a *App) GetDBError() string {
	a.dbErrMu.RLock()
	defer a.dbErrMu.RUnlock()
	return a.dbErr
}

func NewApp() *App {
	return &App{}
}

// startup initializes config, database (GORM AutoMigrate), and services.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// Load .env (godotenv). Nilai bawaan yang ditanam di biner dipakai sebagai
	// cadangan bila berkas .env tidak ditemukan atau tidak lengkap.
	config.LoadWithDefaults(embeddedDotEnv)

	// Connect to database (GORM)
	if err := database.Connect(); err != nil {
		a.setDBErr(err.Error())
		fmt.Fprintf(os.Stderr, "[simarc] DB gagal: %v\n", err)
		log.Printf("[simarc] DB gagal: %v", err)
		return
	}
	a.setDBErr("")
	fmt.Fprintf(os.Stderr, "[simarc] Database tersambung\n")
	log.Printf("[simarc] Database tersambung (host=%s db=%s)", config.App.DBHost, config.App.DBName)

	// Run migration (AutoMigrate all models + schema repairs)
	if err := database.Migrate(); err != nil {
		a.setDBErr("migrasi database gagal: " + err.Error())
		fmt.Fprintf(os.Stderr, "[simarc] Migrasi gagal: %v\n", err)
		log.Printf("[simarc] Migrasi gagal: %v", err)
		return
	}
	fmt.Fprintf(os.Stderr, "[simarc] Migrasi selesai\n")

	// Selaraskan teks klasifikasi dengan relasi jenis_arsip_id. Perbaikan ini
	// menyentuh seluruh baris arsip, jadi dijalankan di LATAR BELAKANG setelah
	// jalur kritis startup. Pemanggilan query data pertama tidak lagi menunggu
	// UPDATE besar selesai (dulu beberapa detik di TiDB Cloud).
	go func() {
		if err := database.SyncJenisArsipFromRelation(); err != nil {
			log.Printf("[simarc] Gagal menyelaraskan klasifikasi arsip: %v", err)
			return
		}
		log.Printf("[simarc] Klasifikasi SPJ/Non-SPJ terselaras dengan relasi")
	}()

	// Pastikan tabel hak akses memiliki bentuk kanonik (id UUID pada pivot,
	// indeks unik pasangan role+izin, kolom audit) tanpa AutoMigrate penuh.
	if err := database.EnsureAccessControlSchema(); err != nil {
		log.Printf("[simarc] Perbaikan skema hak akses gagal: %v", err)
	}

	// Seed role, katalog izin, dan akun bawaan secara idempoten.
	database.SeedIfNeeded()

	// Hangatkan cache data berat di latar belakang. Proses ini berjalan
	// bersamaan dengan pemuatan bundle frontend, sehingga landing page dan
	// navigasi pertama langsung memakai data yang sudah siap.
	go a.ListArsipDetail()
	go a.GetMasterOptions()
	go a.GetDashboardStats()
	go a.GetDashboardExtras()
}

// shutdown closes the database connection.
func (a *App) shutdown(ctx context.Context) {
	if database.DB != nil {
		if sqlDB, err := database.DB.DB(); err == nil {
			sqlDB.Close()
		}
	}
}

// GetStatus returns application status.
func (a *App) GetStatus() map[string]interface{} {
	dbOK := database.Connected()
	return map[string]interface{}{
		"app":      "SIMARC",
		"db_ok":    dbOK,
		"db_error": a.GetDBError(),
		"os":       runtime.GOOS,
		"arch":     runtime.GOARCH,
	}
}

// ReconnectDB mencoba menyambung ulang ke TiDB Cloud tanpa menutup aplikasi.
// Dipakai tombol "Coba lagi" pada pemberitahuan database di antarmuka.
func (a *App) ReconnectDB() map[string]interface{} {
	config.LoadWithDefaults(embeddedDotEnv)
	if err := database.Connect(); err != nil {
		a.setDBErr(err.Error())
		log.Printf("[simarc] Sambung ulang DB gagal: %v", err)
		return map[string]interface{}{"ok": false, "db_error": err.Error()}
	}
	if err := database.Migrate(); err != nil {
		a.setDBErr("migrasi database gagal: " + err.Error())
		log.Printf("[simarc] Migrasi setelah sambung ulang gagal: %v", err)
		return map[string]interface{}{"ok": false, "db_error": a.GetDBError()}
	}
	go func() { _ = database.SyncJenisArsipFromRelation() }()
	_ = database.EnsureAccessControlSchema()
	database.SeedIfNeeded()
	a.setDBErr("")
	a.invalidateMasterCache()
	go a.ListArsipDetail()
	go a.GetMasterOptions()
	go a.GetDashboardStats()
	go a.GetDashboardExtras()
	log.Printf("[simarc] Database tersambung ulang (host=%s db=%s)", config.App.DBHost, config.App.DBName)
	return map[string]interface{}{"ok": true, "db_error": ""}
}

// PingBackend confirms bindings work.
func (a *App) PingBackend() string {
	return fmt.Sprintf("pong @ %s", time.Now().Format("15:04:05"))
}

// QuitApp exits the application cleanly (dipanggil dari menu "Keluar").
func (a *App) QuitApp() {
	platformQuit(a.ctx)
}

// AppVersion mengembalikan versi aplikasi yang sedang berjalan.
// Nilai diisi saat build: -ldflags "-X main.appVersion=v1.2.3".
func (a *App) AppVersion() string {
	if v := strings.TrimSpace(os.Getenv("SIMARC_VERSION")); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	if v := strings.TrimSpace(appVersion); v != "" {
		return strings.TrimPrefix(v, "v")
	}
	return "0.0.0"
}

// GetUpdateInfo memeriksa apakah tersedia rilis terbaru di GitHub Releases
// (atau SIMARC_UPDATE_URL bila diarahkan ke server sendiri).
//
// Kegagalan jaringan tidak dikembalikan sebagai error agar UI tetap bisa
// dibuka; pesannya disertakan pada field "error".
func (a *App) GetUpdateInfo() (map[string]interface{}, error) {
	feed := strings.TrimSpace(os.Getenv("SIMARC_UPDATE_URL"))
	if feed == "" {
		feed = updater.DefaultFeedURL
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	info, err := updater.Check(ctx, a.AppVersion(), feed)
	if err != nil {
		log.Printf("[simarc] pemeriksaan pembaruan gagal: %v", err)
		return map[string]interface{}{
			"hasUpdate": false,
			"current":   a.AppVersion(),
			"error":     err.Error(),
		}, nil
	}
	log.Printf("[simarc] cek pembaruan: saat ini=%s, rilis terbaru=%s, tersedia=%v",
		info.Current, info.Latest, info.HasUpdate)
	return info.Map(), nil
}

// ApplyUpdate mengunduh paket, memverifikasi checksum, lalu memasangnya.
// Setelah berhasil aplikasi akan dibuka ulang (otomatis di Windows; lewat
// RestartApp di Linux).
func (a *App) ApplyUpdate(downloadURL, sha256 string) (map[string]interface{}, error) {
	if strings.TrimSpace(downloadURL) == "" {
		return nil, errors.New("URL pembaruan kosong")
	}
	log.Printf("[simarc] permintaan pembaruan diterima")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	dl, err := updater.Download(ctx, downloadURL, sha256)
	if err != nil {
		log.Printf("[simarc] unduh pembaruan gagal: %v", err)
		return nil, err
	}
	log.Printf("[simarc] paket terunduh: %s (%d byte, sha256=%s)", dl.AssetName, dl.Size, dl.SHA256)

	res, err := updater.Apply(dl.Path, dl.AssetName)
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(dl.Path))
		log.Printf("[simarc] pemasangan pembaruan gagal: %v", err)
		return nil, err
	}
	log.Printf("[simarc] pemasangan dipicu (dikelola pembaru=%v)", res.RestartedByUpdater)
	if res.RestartedByUpdater {
		// Beri waktu frontend merender pesan "Memperbarui…" sebelum aplikasi
		// ditutup oleh skrip pembaru. Skrip tetap menunggu PID ini keluar.
		time.AfterFunc(1500*time.Millisecond, func() { platformQuit(a.ctx) })
		return map[string]interface{}{"ok": true, "restarting": true}, nil
	}
	return map[string]interface{}{"ok": true, "restarting": false}, nil
}

// RestartApp membuka ulang aplikasi setelah pembaruan dipasang.
func (a *App) RestartApp() {
	if err := updater.Relaunch(); err != nil {
		log.Printf("[simarc] gagal membuka ulang aplikasi: %v", err)
	}
	platformQuit(a.ctx)
}

// ListArsip returns recent arsip records.
func (a *App) ListArsip() []map[string]interface{} {
	if database.DB == nil {
		return []map[string]interface{}{}
	}
	var arsip []models.Arsip
	database.DB.Order("created_at desc").Limit(200).Find(&arsip)
	result := make([]map[string]interface{}, len(arsip))
	for i, ar := range arsip {
		result[i] = map[string]interface{}{
			"id":      ar.ID,
			"nomor":   ar.NomorArsip,
			"nama":    ar.NamaArsip,
			"status":  ar.StatusArsip,
			"created": ar.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated": ar.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
	}
	return result
}

// GetDashboardStats returns KPI data matching the reference app's dashboard.
func (a *App) GetDashboardStats() map[string]interface{} {
	if database.DB == nil {
		return map[string]interface{}{"error": "database not connected"}
	}
	if cached, ok := a.getDashStatsCache(); ok {
		return cached
	}
	dashStatsMu.Lock()
	defer dashStatsMu.Unlock()
	if cached, ok := a.getDashStatsCache(); ok {
		return cached
	}
	db := database.DB

	var stats struct {
		Total          int64 `gorm:"column:total"`
		TotalItems     int64 `gorm:"column:total_items"`
		Aktif          int64 `gorm:"column:aktif"`
		Inaktif        int64 `gorm:"column:inaktif"`
		SiapPenyusutan int64 `gorm:"column:siap_penyusutan"`
		Musnah         int64 `gorm:"column:musnah"`
		WithFile       int64 `gorm:"column:with_file"`
		WithoutFile    int64 `gorm:"column:without_file"`
		Spj            int64 `gorm:"column:spj"`
		NonSpj         int64 `gorm:"column:non_spj"`
		Unclassified   int64 `gorm:"column:unclassified"`
	}
	var pemberkasanCount int64
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		db.Raw(`
		SELECT
			COUNT(*) as total,
			COALESCE(SUM(a.jumlah), 0) as total_items,
			SUM(CASE WHEN a.status_arsip IN ('aktif','diberkaskan') THEN 1 ELSE 0 END) as aktif,
			SUM(CASE WHEN a.status_arsip = 'inaktif' THEN 1 ELSE 0 END) as inaktif,
			SUM(CASE WHEN a.status_arsip = 'siap_penyusutan' THEN 1 ELSE 0 END) as siap_penyusutan,
			SUM(CASE WHEN a.status_arsip = 'musnah' THEN 1 ELSE 0 END) as musnah,
			SUM(CASE WHEN a.file_path IS NOT NULL AND TRIM(a.file_path) != '' THEN 1 ELSE 0 END) as with_file,
			SUM(CASE WHEN a.file_path IS NULL OR TRIM(a.file_path) = '' THEN 1 ELSE 0 END) as without_file,
			SUM(CASE WHEN COALESCE(j.kode_jenis, a.jenis_arsip) = 'SPJ' THEN 1 ELSE 0 END) as spj,
			SUM(CASE WHEN COALESCE(j.kode_jenis, a.jenis_arsip) IN ('NON_SPJ','Non SPJ') THEN 1 ELSE 0 END) as non_spj,
			SUM(CASE WHEN j.id IS NULL AND (a.jenis_arsip IS NULL OR a.jenis_arsip NOT IN ('SPJ','Non SPJ')) THEN 1 ELSE 0 END) as unclassified
		FROM arsip a
		LEFT JOIN jenis_arsip j ON j.id = a.jenis_arsip_id
		WHERE a.deleted_at IS NULL
	`).Scan(&stats)
	}()
	go func() {
		defer wg.Done()
		db.Model(&models.Pemberkasan{}).Count(&pemberkasanCount)
	}()
	wg.Wait()

	out := map[string]interface{}{
		"total":           stats.Total,
		"total_items":     stats.TotalItems,
		"aktif":           stats.Aktif,
		"inaktif":         stats.Inaktif,
		"siap_penyusutan": stats.SiapPenyusutan,
		"musnah":          stats.Musnah,
		"with_file":       stats.WithFile,
		"without_file":    stats.WithoutFile,
		"spj":             stats.Spj,
		"non_spj":         stats.NonSpj,
		"unclassified":    stats.Unclassified,
		"pemberkasan":     pemberkasanCount,
	}
	a.setDashStatsCache(out)
	return out
}

// GetProfile mengembalikan identitas sesi yang benar-benar login. Mode publik
// tidak lagi meminjam identitas pengguna aktif pertama.
func (a *App) GetProfile() map[string]interface{} {
	if a.currentProfile != nil {
		return a.currentProfile
	}
	return map[string]interface{}{
		"name":       "Pengguna",
		"role":       "Publik",
		"isLoggedIn": false,
		"isAdmin":    false,
	}
}

// Login memverifikasi username/password (hash bcrypt pada tabel users).
// Sukses → profil tersimpan di sesi aplikasi dan dikembalikan.
// Gagal → error dikirim ke frontend (reject promise) untuk ditampilkan.
func (a *App) Login(username, password string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if strings.TrimSpace(username) == "" || password == "" {
		return nil, fmt.Errorf("username dan password wajib diisi")
	}
	var u models.User
	if err := database.DB.Preload("Role").Where("username = ?", strings.TrimSpace(username)).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("username tidak ditemukan")
		}
		return nil, fmt.Errorf("query gagal: %v", err)
	}
	if !u.IsActive {
		return nil, fmt.Errorf("akun tidak aktif — hubungi administrator")
	}
	if u.Role == nil || u.Role.Name == "" {
		return nil, fmt.Errorf("role pengguna belum ditentukan")
	}

	now := time.Now()
	if u.LockedUntil != nil && u.LockedUntil.After(now) {
		menit := int(time.Until(*u.LockedUntil).Minutes()) + 1
		return nil, fmt.Errorf("akun terkunci sementara — coba lagi dalam %d menit", menit)
	}
	if u.LockedUntil != nil {
		// Kunci sudah kedaluwarsa: bersihkan sebelum mencoba kata sandi baru.
		_ = database.DB.Model(&models.User{}).Where("id = ?", u.ID).Updates(map[string]interface{}{
			"failed_attempts": 0,
			"locked_until":    nil,
		}).Error
		u.FailedAttempts = 0
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)); err != nil {
		attempts := u.FailedAttempts + 1
		updates := map[string]interface{}{"failed_attempts": attempts}
		pesan := "password salah"
		if attempts >= maxFailedLoginAttempts {
			updates["failed_attempts"] = 0
			updates["locked_until"] = now.Add(loginLockDuration)
			pesan = fmt.Sprintf("password salah %d kali — akun dikunci selama %d menit",
				maxFailedLoginAttempts, int(loginLockDuration.Minutes()))
		} else {
			pesan = fmt.Sprintf("password salah (percobaan %d dari %d)", attempts, maxFailedLoginAttempts)
		}
		_ = database.DB.Model(&models.User{}).Where("id = ?", u.ID).Updates(updates).Error
		return nil, fmt.Errorf("%s", pesan)
	}
	_ = database.DB.Model(&models.User{}).Where("id = ?", u.ID).Updates(map[string]interface{}{
		"last_login_at":   now,
		"failed_attempts": 0,
		"locked_until":    nil,
	}).Error
	a.currentUserID = u.ID
	a.currentProfile = map[string]interface{}{
		"id":         u.ID,
		"name":       u.Name,
		"role":       u.Role.Name,
		"roleId":     u.RoleID,
		"isLoggedIn": true,
		"isAdmin":    u.IsAdmin(),
	}
	a.writeActivity("login", "Masuk ke SIMARC sebagai "+u.Role.Name, "users", u.ID)
	return a.currentProfile, nil
}

// Logout menghabiskan sesi login aplikasi (kembali ke mode publik/viewer).
func (a *App) Logout() {
	if a.currentUserID != "" {
		a.writeActivity("logout", "Mengakhiri sesi SIMARC", "users", a.currentUserID)
	}
	a.currentUserID = ""
	a.currentProfile = nil
}

const (
	maxFailedLoginAttempts = 5
	loginLockDuration      = 15 * time.Minute
)

// arsipDetailRow menampung hasil satu query JOIN arsip + master data.
// Dulu ListArsipDetail memakai 5 Preload terpisah (6 round-trip ke TiDB
// Cloud ≈ 6–8 detik). Dengan JOIN tunggal, seluruh data diambil sekali
// jalan (≈ 2 detik) dan hasilnya di-cache.
type arsipDetailRow struct {
	ID                string     `gorm:"column:id"`
	NomorArsip        string     `gorm:"column:nomor_arsip"`
	NamaArsip         string     `gorm:"column:nama_arsip"`
	Uraian            string     `gorm:"column:uraian"`
	StatusArsip       string     `gorm:"column:status_arsip"`
	UnitKerjaID       string     `gorm:"column:unit_kerja_id"`
	KodeKlasifikasiID string     `gorm:"column:kode_klasifikasi_id"`
	JenisArsipID      *string    `gorm:"column:jenis_arsip_id"`
	PemberkasanID     *string    `gorm:"column:pemberkasan_id"`
	LokasiArsipID     *string    `gorm:"column:lokasi_arsip_id"`
	TanggalDibuat     *time.Time `gorm:"column:tanggal_dibuat"`
	TanggalRetensi    *time.Time `gorm:"column:tanggal_retensi_berakhir"`
	Jumlah            int        `gorm:"column:jumlah"`
	Satuan            string     `gorm:"column:satuan"`
	NilaiAnggaran     *float64   `gorm:"column:nilai_anggaran"`
	NomorSPM          string     `gorm:"column:nomor_spm"`
	FilePath          string     `gorm:"column:file_path"`
	CreatedAt         *time.Time `gorm:"column:created_at"`
	UpdatedAt         *time.Time `gorm:"column:updated_at"`
	UnitNama          *string    `gorm:"column:unit_nama"`
	JenisNama         *string    `gorm:"column:jenis_nama"`
	KKKode            *string    `gorm:"column:kk_kode"`
	KKNama            *string    `gorm:"column:kk_nama"`
	KKPenyusutan      *string    `gorm:"column:kk_penyusutan"`
	KKRetensiAktif    *int       `gorm:"column:kk_retensi_aktif"`
	KKRetensiInaktif  *int       `gorm:"column:kk_retensi_inaktif"`
	LokasiNama        *string    `gorm:"column:lokasi_nama"`
}

// ListArsipDetail returns full arsip records (with joins) for the arsip page.
// Hasil di-cache di memori agar perpindahan halaman (dashboard, arsip,
// landing, laporan, …) tidak mengulang query cloud yang mahal.
func (a *App) ListArsipDetail() []map[string]interface{} {
	if database.DB == nil {
		return []map[string]interface{}{}
	}
	if cached, ok := a.getArsipCache(); ok {
		return cached
	}
	// Hanya satu pemuatan yang berjalan; pemanggil lain menunggu lalu
	// memakai hasil cache yang sama.
	arsipLoadMu.Lock()
	defer arsipLoadMu.Unlock()
	if cached, ok := a.getArsipCache(); ok {
		return cached
	}
	rows := a.queryArsipDetail()
	a.setArsipCache(rows)
	return rows
}

// queryArsipDetail mengambil seluruh arsip beserta relasi master data dalam
// SATU query JOIN (bukan 6 query Preload).
func (a *App) queryArsipDetail() []map[string]interface{} {
	result := []map[string]interface{}{}
	var rows []arsipDetailRow
	err := database.DB.Raw(`
		SELECT
			a.id, a.nomor_arsip, a.nama_arsip, a.uraian, a.status_arsip,
			a.unit_kerja_id, a.kode_klasifikasi_id, a.jenis_arsip_id,
			a.pemberkasan_id, a.lokasi_arsip_id, a.tanggal_dibuat,
			a.tanggal_retensi_berakhir, a.jumlah, a.satuan,
			a.nilai_anggaran, a.nomor_spm, a.file_path,
			a.created_at, a.updated_at,
			u.nama_unit    AS unit_nama,
			j.nama_jenis   AS jenis_nama,
			k.kode_klasifikasi AS kk_kode,
			k.nama_klasifikasi AS kk_nama,
			k.penyusutan_arsip AS kk_penyusutan,
			k.retensi_aktif    AS kk_retensi_aktif,
			k.retensi_inaktif  AS kk_retensi_inaktif,
			l.nama_lokasi  AS lokasi_nama
		FROM arsip a
		LEFT JOIN unit_kerja       u ON u.id = a.unit_kerja_id       AND u.deleted_at IS NULL
		LEFT JOIN jenis_arsip      j ON j.id = a.jenis_arsip_id
		LEFT JOIN kode_klasifikasi k ON k.id = a.kode_klasifikasi_id AND k.deleted_at IS NULL
		LEFT JOIN lokasi_arsips    l ON l.id = a.lokasi_arsip_id     AND l.deleted_at IS NULL
		WHERE a.deleted_at IS NULL
		ORDER BY a.created_at DESC
	`).Scan(&rows).Error
	if err != nil {
		fmt.Fprintf(os.Stderr, "[simarc] gagal memuat arsip: %v\n", err)
		return result
	}

	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	intv := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	tgl := func(p *time.Time) string {
		if p == nil {
			return ""
		}
		return p.Format("2006-01-02")
	}
	ts := func(p *time.Time) string {
		if p == nil {
			return ""
		}
		return p.Format("2006-01-02 15:04:05")
	}

	for _, ar := range rows {
		unit, kategori := "-", "Umum"
		if u := str(ar.UnitNama); u != "" {
			unit = u
		}
		if j := str(ar.JenisNama); j != "" {
			kategori = j
		}
		lokasi := str(ar.LokasiNama)
		if lokasi == "" {
			lokasi = "—"
		}
		result = append(result, map[string]interface{}{
			"id":        ar.ID,
			"nomor":     ar.NomorArsip,
			"nama":      ar.NamaArsip,
			"uraian":    ar.Uraian,
			"status":    ar.StatusArsip,
			"unit":      unit,
			"kategori":  kategori,
			"jenisName": kategori,
			"tanggal":   tgl(ar.TanggalDibuat),
			"jumlah":    ar.Jumlah,
			"satuan":    ar.Satuan,
			"nilai":     ar.NilaiAnggaran,
			"nomor_spm": ar.NomorSPM,
			"nomorSPM":  ar.NomorSPM,
			// ID relasi untuk filter lengkap halaman publik/landing.
			"unitId":                 ar.UnitKerjaID,
			"kodeKlasifikasiId":      ar.KodeKlasifikasiID,
			"jenisArsipId":           derefStr(ar.JenisArsipID),
			"pemberkasanId":          derefStr(ar.PemberkasanID),
			"lokasiArsipId":          derefStr(ar.LokasiArsipID),
			"tanggalRetensiBerakhir": tgl(ar.TanggalRetensi),
			"kodeKlasifikasiTxt":     str(ar.KKKode),
			// Relasi arsip → kode_klasifikasi: dipakai halaman Pemusnahan untuk
			// mendeteksi arsip berkategori penyusutan "musnah" secara otomatis.
			"kodeKlasifikasiNama": str(ar.KKNama),
			"penyusutanArsip":     strings.ToLower(strings.TrimSpace(str(ar.KKPenyusutan))),
			"retensiAktif":        intv(ar.KKRetensiAktif),
			"retensiInaktif":      intv(ar.KKRetensiInaktif),
			"lokasi":              lokasi,
			"berkas":              ar.FilePath != "",
			"filePath":            ar.FilePath,
			"created":             ts(ar.CreatedAt),
			"updated":             ts(ar.UpdatedAt),
		})
	}
	return result
}

// derefStr nil-aman untuk kolom relasi *string.
func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// GetMasterOptions returns master-data dropdown options for the arsip filter panel.
// Enam tabel master diambil secara paralel (bukan berurutan) dan hasilnya
// di-cache, sehingga total waktu turun dari ~jumlah semua query menjadi
// ~query terlama. Cache diinvalidasi setiap ada perubahan master data.
func (a *App) GetMasterOptions() map[string][]map[string]interface{} {
	// Cache diperiksa LEBIH DAHULU supaya dropdown tetap terisi bila koneksi
	// database sempat putus sesaat setelah data berhasil dimuat.
	if cached, ok := a.getOptsCache(); ok {
		return cached
	}
	optsLoadMu.Lock()
	defer optsLoadMu.Unlock()
	if cached, ok := a.getOptsCache(); ok {
		return cached
	}
	if database.DB == nil {
		log.Printf("[simarc] master options kosong: database belum tersambung")
		return map[string][]map[string]interface{}{}
	}

	out := map[string][]map[string]interface{}{}
	var mu sync.Mutex
	var failed bool
	// set menyimpan hasil sekaligus menandai query gagal. Query yang gagal
	// TIDAK boleh mengisi cache dengan array kosong, karena hal itu membuat
	// dropdown kosong selama TTL meski database sudah pulih.
	set := func(key string, rows []map[string]interface{}, queryErr error) {
		if queryErr != nil {
			log.Printf("[simarc] gagal memuat master %s: %v", key, queryErr)
		}
		if rows == nil {
			rows = []map[string]interface{}{}
		}
		mu.Lock()
		out[key] = rows
		if queryErr != nil {
			failed = true
		}
		mu.Unlock()
	}

	var wg sync.WaitGroup
	wg.Add(6)

	go func() {
		defer wg.Done()
		var units []models.UnitKerja
		err := database.DB.Order("nama_unit asc").Find(&units).Error
		u := make([]map[string]interface{}, len(units))
		for i, r := range units {
			u[i] = map[string]interface{}{"id": r.ID, "name": r.NamaUnit}
		}
		set("unitKerja", u, err)
	}()

	go func() {
		defer wg.Done()
		var klas []models.KodeKlasifikasi
		err := database.DB.Order("kode_klasifikasi asc").Find(&klas).Error
		k := make([]map[string]interface{}, len(klas))
		for i, r := range klas {
			k[i] = map[string]interface{}{
				"id": r.ID, "name": r.KodeKlasifikasi + " - " + r.NamaKlasifikasi,
				"kode": r.KodeKlasifikasi, "nama": r.NamaKlasifikasi,
				"retensiAktif": r.RetensiAktif, "retensiInaktif": r.RetensiInaktif,
				"penyusutanArsip": r.PenyusutanArsip, "klasifikasiKeamanan": r.KlasifikasiKeamanan,
				"unitPengolah": r.UnitPengolah,
			}
		}
		set("kodeKlasifikasi", k, err)
	}()

	go func() {
		defer wg.Done()
		var lokasi []models.LokasiArsip
		err := database.DB.Order("nama_lokasi asc").Find(&lokasi).Error
		l := make([]map[string]interface{}, len(lokasi))
		for i, r := range lokasi {
			l[i] = map[string]interface{}{
				"id": r.ID, "name": r.NamaLokasi,
				"deskripsi": r.Deskripsi, "kapasitas": derefStr(r.Kapasitas),
			}
		}
		set("lokasiArsip", l, err)
	}()

	go func() {
		defer wg.Done()
		var jenis []models.JenisArsip
		err := database.DB.Order("nama_jenis asc").Find(&jenis).Error
		j := make([]map[string]interface{}, len(jenis))
		for i, r := range jenis {
			j[i] = map[string]interface{}{
				"id": r.ID, "name": r.NamaJenis,
				"kode": r.KodeJenis, "keterangan": r.Keterangan,
			}
		}
		set("jenisArsip", j, err)
	}()

	go func() {
		defer wg.Done()
		var berkas []models.Pemberkasan
		err := database.DB.Order("nama_pemberkasan asc").Find(&berkas).Error
		p := make([]map[string]interface{}, len(berkas))
		for i, r := range berkas {
			p[i] = map[string]interface{}{
				"id": r.ID, "name": r.NamaPemberkasan,
				"kode": r.KodeBerkas, "tahun": r.Tahun, "status": r.StatusBerkas,
				"unitKerjaId": derefStr(r.UnitKerjaID), "kodeKlasifikasiId": derefStr(r.KodeKlasifikasiID),
			}
		}
		set("pemberkasan", p, err)
	}()

	go func() {
		defer wg.Done()
		var roles []models.Role
		err := database.DB.Order("name asc").Find(&roles).Error
		r := make([]map[string]interface{}, len(roles))
		for i, role := range roles {
			r[i] = map[string]interface{}{"id": role.ID, "name": role.Name}
		}
		set("roles", r, err)
	}()

	wg.Wait()
	log.Printf("[simarc] master options: unit=%d klasifikasi=%d lokasi=%d jenis=%d berkas=%d role=%d",
		len(out["unitKerja"]), len(out["kodeKlasifikasi"]), len(out["lokasiArsip"]),
		len(out["jenisArsip"]), len(out["pemberkasan"]), len(out["roles"]))

	// Hasil kosong akibat gangguan jaringan TIDAK boleh di-cache. Tanpa ini,
	// dropdown tetap kosong sampai TTL habis meskipun database sudah pulih.
	if !shouldCacheOpts(out, failed) {
		log.Printf("[simarc] master options tidak di-cache (query gagal=%v)", failed)
		return out
	}
	a.setOptsCache(out)
	return out
}

// shouldCacheOpts menolak cache bila ada query gagal atau dua master wajib
// (unit kerja dan kode klasifikasi) kosong. Master lain boleh kosong pada
// instalasi baru, tetapi dua daftar ini selalu dibutuhkan form arsip.
func shouldCacheOpts(out map[string][]map[string]interface{}, failed bool) bool {
	if failed {
		return false
	}
	return len(out["unitKerja"]) > 0 && len(out["kodeKlasifikasi"]) > 0
}

// RefreshMasterOptions memaksa pengambilan ulang master data. Dipanggil UI
// saat dropdown kosong sehingga pengguna tidak perlu menutup aplikasi.
func (a *App) RefreshMasterOptions() map[string][]map[string]interface{} {
	a.invalidateMasterCache()
	// Gangguan jaringan sesaat kerap meninggalkan pool koneksi yang sudah
	// mati. Bila ping gagal, buka sambungan baru sebelum mengambil data.
	if !database.Connected() {
		config.LoadWithDefaults(embeddedDotEnv)
		if err := database.Connect(); err != nil {
			a.setDBErr(err.Error())
			log.Printf("[simarc] muat ulang master gagal: %v", err)
			return map[string][]map[string]interface{}{}
		}
		a.setDBErr("")
	}
	return a.GetMasterOptions()
}

// ListPeminjaman returns archive borrowing (peminjaman) records joined with
// the arsip detail (for the Detail modal) and the peminat (user).
func (a *App) ListPeminjaman() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	var list []models.PeminjamanArsip
	database.DB.Preload("Arsip").Preload("User").Order("created_at desc").Find(&list)
	for _, p := range list {
		row := map[string]interface{}{
			"id":                    p.ID,
			"arsipId":               p.ArsipID,
			"peminjamanStatus":      p.Status,
			"peminjam":              "",
			"tanggalPinjam":         "",
			"tanggalKembaliRencana": "",
			"tanggalKembaliAktual":  "",
			"keperluan":             p.Keperluan,
			"created":               p.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":               p.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
		if p.User != nil {
			row["peminjam"] = p.User.Name
		}
		if p.TanggalPinjam != nil {
			row["tanggalPinjam"] = p.TanggalPinjam.Format("2006-01-02")
		}
		if p.TanggalKembaliRencana != nil {
			row["tanggalKembaliRencana"] = p.TanggalKembaliRencana.Format("2006-01-02")
		}
		if p.TanggalKembaliAktual != nil {
			row["tanggalKembaliAktual"] = p.TanggalKembaliAktual.Format("2006-01-02")
		}
		if p.Arsip != nil {
			ar := p.Arsip
			unit := "-"
			if ar.UnitKerja != nil && ar.UnitKerja.NamaUnit != "" {
				unit = ar.UnitKerja.NamaUnit
			}
			kategori := "Umum"
			if ar.JenisArsipRel != nil && ar.JenisArsipRel.NamaJenis != "" {
				kategori = ar.JenisArsipRel.NamaJenis
			}
			tanggal := ""
			if ar.TanggalDibuat != nil {
				tanggal = ar.TanggalDibuat.Format("2006-01-02")
			}
			row["nomor"] = ar.NomorArsip
			row["nama"] = ar.NamaArsip
			row["uraian"] = ar.Uraian
			row["status"] = ar.StatusArsip
			row["unit"] = unit
			row["kategori"] = kategori
			row["jenisName"] = kategori
			row["tanggal"] = tanggal
			row["jumlah"] = ar.Jumlah
			row["satuan"] = ar.Satuan
			row["nilai"] = ar.NilaiAnggaran
			row["nomor_spm"] = ar.NomorSPM
			row["berkas"] = ar.FilePath != ""
			row["created"] = ar.CreatedAt.Format("2006-01-02 15:04:05")
			row["updated"] = ar.UpdatedAt.Format("2006-01-02 15:04:05")
		}
		result = append(result, row)
	}
	return result
}

// ListPemberkasan returns archive berkas (pemberkasan) with the arsip
// aggregates and the representative arsip fields for the Detail modal.
func (a *App) ListPemberkasan() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	var berkas []models.Pemberkasan
	database.DB.Preload("Arsip").Order("tahun asc, nama_pemberkasan asc").Find(&berkas)
	for _, b := range berkas {
		row := map[string]interface{}{
			"id":                b.ID,
			"kodeBerkas":        b.KodeBerkas,
			"namaPemberkasan":   b.NamaPemberkasan,
			"tahun":             b.Tahun,
			"statusBerkas":      b.StatusBerkas,
			"unitKerjaId":       derefStr(b.UnitKerjaID),
			"kodeKlasifikasiId": derefStr(b.KodeKlasifikasiID),
			"created":           b.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":           b.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
		if b.TanggalMulai != nil {
			row["tanggalMulai"] = b.TanggalMulai.Format("2006-01-02")
		}
		if b.TanggalTutup != nil {
			row["tanggalTutup"] = b.TanggalTutup.Format("2006-01-02")
		}
		if b.UnitKerja != nil {
			row["unitKerja"] = b.UnitKerja.NamaUnit
		}
		if len(b.Arsip) > 0 {
			ar := b.Arsip[0]
			unit := "-"
			if ar.UnitKerja != nil && ar.UnitKerja.NamaUnit != "" {
				unit = ar.UnitKerja.NamaUnit
			}
			kategori := "Umum"
			if ar.JenisArsipRel != nil && ar.JenisArsipRel.NamaJenis != "" {
				kategori = ar.JenisArsipRel.NamaJenis
			}
			tanggal := ""
			if ar.TanggalDibuat != nil {
				tanggal = ar.TanggalDibuat.Format("2006-01-02")
			}
			row["arsipId"] = ar.ID
			row["nomor"] = ar.NomorArsip
			row["nama"] = ar.NamaArsip
			row["uraian"] = ar.Uraian
			row["status"] = ar.StatusArsip
			row["unit"] = unit
			row["kategori"] = kategori
			row["jenisName"] = kategori
			row["tanggal"] = tanggal
			row["jumlah"] = ar.Jumlah
			row["satuan"] = ar.Satuan
			row["nilai"] = ar.NilaiAnggaran
			row["nomor_spm"] = ar.NomorSPM
			row["berkas"] = ar.FilePath != ""
			row["created"] = ar.CreatedAt.Format("2006-01-02 15:04:05")
			row["updated"] = ar.UpdatedAt.Format("2006-01-02 15:04:05")
		}
		row["arsipCount"] = len(b.Arsip)
		result = append(result, row)
	}
	return result
}

// ListPemusnahan returns destruction (pemusnahan) requests joined with arsip.
func (a *App) ListPemusnahan() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	var list []models.PemusnahanArsip
	database.DB.Preload("Arsip").Preload("UserPengaju").Order("created_at desc").Find(&list)
	for _, p := range list {
		row := map[string]interface{}{
			"id":                 p.ID,
			"arsipId":            p.ArsipID,
			"status":             p.Status,
			"namaKegiatan":       p.NamaKegiatan,
			"tanggalPelaksanaan": "",
			"alasanPengajuan":    p.AlasanPengajuan,
			"keteranganApprove":  p.KeteranganApprove,
			"keterangan":         p.Keterangan,
			"userPengaju":        "",
			"tanggalPengajuan":   "",
			"isAuto":             p.IsAuto,
			"created":            p.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":            p.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
		if p.UserPengaju != nil {
			row["userPengaju"] = p.UserPengaju.Name
		}
		if p.TanggalPelaksanaan != nil {
			row["tanggalPelaksanaan"] = p.TanggalPelaksanaan.Format("2006-01-02")
		}
		if p.TanggalPengajuan != nil {
			row["tanggalPengajuan"] = p.TanggalPengajuan.Format("2006-01-02")
		}
		if p.Arsip != nil {
			ar := p.Arsip
			unit := "-"
			if ar.UnitKerja != nil && ar.UnitKerja.NamaUnit != "" {
				unit = ar.UnitKerja.NamaUnit
			}
			kategori := "Umum"
			if ar.JenisArsipRel != nil && ar.JenisArsipRel.NamaJenis != "" {
				kategori = ar.JenisArsipRel.NamaJenis
			}
			tanggal := ""
			if ar.TanggalDibuat != nil {
				tanggal = ar.TanggalDibuat.Format("2006-01-02")
			}
			row["nomor"] = ar.NomorArsip
			row["nama"] = ar.NamaArsip
			row["uraian"] = ar.Uraian
			row["status"] = ar.StatusArsip
			row["unit"] = unit
			row["kategori"] = kategori
			row["jenisName"] = kategori
			row["tanggal"] = tanggal
			row["jumlah"] = ar.Jumlah
			row["satuan"] = ar.Satuan
			row["nilai"] = ar.NilaiAnggaran
			row["nomor_spm"] = ar.NomorSPM
			row["berkas"] = ar.FilePath != ""
			row["created"] = ar.CreatedAt.Format("2006-01-02 15:04:05")
			row["updated"] = ar.UpdatedAt.Format("2006-01-02 15:04:05")
		}
		result = append(result, row)
	}
	return result
}

// ListActivityLogs returns recent activity log entries joined with the actor.
func (a *App) ListActivityLogs() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	var logs []models.ActivityLog
	database.DB.Preload("User").Order("created_at desc").Limit(200).Find(&logs)
	for _, lg := range logs {
		userName := "Sistem"
		if lg.User != nil && lg.User.Name != "" {
			userName = lg.User.Name
		}
		result = append(result, map[string]interface{}{
			"id":          lg.ID,
			"userId":      lg.UserID,
			"userName":    userName,
			"action":      lg.Action,
			"description": lg.Description,
			"modelType":   lg.ModelType,
			"modelId":     lg.ModelID,
			"createdAt":   lg.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return result
}

// ListUsers returns system user accounts for master-data pages.
func (a *App) ListUsers() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	var users []models.User
	database.DB.Preload("Role").Preload("UnitKerja").Order("created_at desc").Find(&users)
	for _, u := range users {
		row := map[string]interface{}{
			"id":        u.ID,
			"username":  u.Username,
			"name":      u.Name,
			"role":      "",
			"roleId":    u.RoleID,
			"unitKerja": "",
			"unitId":    derefStr(u.UnitKerjaID),
			"isActive":  u.IsActive,
			"created":   u.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":   u.UpdatedAt.Format("2006-01-02 15:04:05"),
		}
		if u.Role != nil {
			row["role"] = u.Role.Name
		}
		if u.UnitKerja != nil {
			row["unitKerja"] = u.UnitKerja.NamaUnit
		}
		if u.LastLoginAt != nil {
			row["lastLogin"] = u.LastLoginAt.Format("2006-01-02 15:04:05")
		}
		result = append(result, row)
	}
	return result
}

// CreatePeminjaman creates a new archive borrowing (peminjaman) request.
func (a *App) CreatePeminjaman(arsipId, userId, keperluan, tanggalPinjam, tanggalKembaliRencana string) (map[string]interface{}, error) {
	if err := a.requirePermission("peminjaman.manage"); err != nil {
		return nil, err
	}
	var pinjam, kembali *time.Time
	if t, err := time.Parse("2006-01-02", tanggalPinjam); err == nil {
		pinjam = &t
	}
	if t, err := time.Parse("2006-01-02", tanggalKembaliRencana); err == nil {
		kembali = &t
	}
	p := models.PeminjamanArsip{
		ID:                    uuid.NewString(),
		ArsipID:               arsipId,
		UserID:                userId,
		Keperluan:             keperluan,
		Status:                "pending",
		TanggalPinjam:         pinjam,
		TanggalKembaliRencana: kembali,
	}
	if err := database.DB.Create(&p).Error; err != nil {
		return map[string]interface{}{"error": err.Error()}, err
	}
	return map[string]interface{}{"id": p.ID, "status": p.Status}, nil
}

// CreateArsip creates a new arsip record.
func (a *App) CreateArsip(nomor, nama, uraian, status, kelas, unit, lokasi string, nilai float64) (map[string]interface{}, error) {
	if err := a.requirePermission("arsip.create"); err != nil {
		return nil, err
	}
	nomor = strings.TrimSpace(nomor)
	if nomor != "" {
		dipakai, err := nomorArsipSudahDigunakan(nomor, "")
		if err != nil {
			return nil, fmt.Errorf("gagal memeriksa nomor arsip: %v", err)
		}
		if dipakai {
			return nil, fmt.Errorf("nomor arsip %q sudah digunakan — gunakan nomor lain", nomor)
		}
	}

	// Generate UUID for ID
	id := uuid.New().String()

	// Parse status
	statusEnum := "aktif"
	if status != "" {
		statusEnum = status
	}

	// Parse kelas (kode klasifikasi)
	kelasID := kelas

	// Parse unit (unit kerja)
	unitID := unit

	// Create arsip record
	var lokasiPtr *string = nil
	if lokasi != "" {
		lokasiPtr = &lokasi
	}

	var nilaiPtr *float64 = nil
	if nilai != 0 {
		nilaiPtr = &nilai
	}

	var tanggalDibuat time.Time = time.Now().Local()
	tanggalDibuatPtr := &tanggalDibuat

	arsip := models.Arsip{
		ID:                  id,
		NomorArsip:          nomor,
		NamaArsip:           nama,
		Uraian:              uraian,
		StatusArsip:         statusEnum,
		KodeKlasifikasiID:   kelasID,
		UnitKerjaID:         unitID,
		LokasiArsipID:       lokasiPtr,
		TanggalDibuat:       tanggalDibuatPtr,
		TanggalRetensiAkhir: nil,
		NilaiAnggaran:       nilaiPtr,
		Nominal:             nil,
		JenisArsip:          "",
		NomorSPM:            "",
		FilePath:            "",
		FileName:            "",
		OcrText:             "",
		OcrFullText:         "",
		Tags:                "",
		StatusReview:        false,
		Jumlah:              1,
		Satuan:              "Berkas",
		GoogleDriveFileID:   "",
		GoogleDriveURL:      "",
		CreatedAt:           time.Now().Local(),
		UpdatedAt:           time.Now().Local(),
		DeletedAt:           gorm.DeletedAt{},
	}

	if err := database.DB.Create(&arsip).Error; err != nil {
		return map[string]interface{}{"error": err.Error()}, err
	}

	return map[string]interface{}{"id": arsip.ID, "status": arsip.StatusArsip, "nomor": arsip.NomorArsip}, nil
}

// ListPenyusutan returns arsip yang kriteria retensinya sudah habis (siap diproses pemusnahan).
func (a *App) ListPenyusutan() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	arsipList := (&services.SmartDisposalService{}).GetEligibleArsip()
	for _, ar := range arsipList {
		unit := "-"
		if ar.UnitKerja != nil && ar.UnitKerja.NamaUnit != "" {
			unit = ar.UnitKerja.NamaUnit
		}
		kategori := "Umum"
		if ar.JenisArsipRel != nil && ar.JenisArsipRel.NamaJenis != "" {
			kategori = ar.JenisArsipRel.NamaJenis
		}
		tanggal := ""
		if ar.TanggalDibuat != nil {
			tanggal = ar.TanggalDibuat.Format("2006-01-02")
		}
		retensi := ""
		if ar.TanggalRetensiAkhir != nil {
			retensi = ar.TanggalRetensiAkhir.Format("2006-01-02")
		}
		result = append(result, map[string]interface{}{
			"id":                     ar.ID,
			"nomor":                  ar.NomorArsip,
			"nama":                   ar.NamaArsip,
			"uraian":                 ar.Uraian,
			"status":                 ar.StatusArsip,
			"unit":                   unit,
			"kategori":               kategori,
			"jenisName":              kategori,
			"tanggal":                tanggal,
			"tanggalRetensiBerakhir": retensi,
			"jumlah":                 ar.Jumlah,
			"satuan":                 ar.Satuan,
			"nilai":                  ar.NilaiAnggaran,
			"nomor_spm":              ar.NomorSPM,
			"berkas":                 ar.FilePath != "",
			"created":                ar.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":                ar.UpdatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return result
}

// ListRetensiExpiring returns arsip yang retensi berakhir dalam rentang hari.
func (a *App) ListRetensiExpiring(days int) []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	if days <= 0 {
		days = 90
	}
	arsipList := (&services.RetentionSchedulerService{}).GetExpiringArsip(days)
	for _, ar := range arsipList {
		unit := "-"
		if ar.UnitKerja != nil && ar.UnitKerja.NamaUnit != "" {
			unit = ar.UnitKerja.NamaUnit
		}
		kategori := "Umum"
		if ar.JenisArsipRel != nil && ar.JenisArsipRel.NamaJenis != "" {
			kategori = ar.JenisArsipRel.NamaJenis
		}
		tanggal := ""
		if ar.TanggalDibuat != nil {
			tanggal = ar.TanggalDibuat.Format("2006-01-02")
		}
		retensi := ""
		if ar.TanggalRetensiAkhir != nil {
			retensi = ar.TanggalRetensiAkhir.Format("2006-01-02")
		}
		result = append(result, map[string]interface{}{
			"id":                     ar.ID,
			"nomor":                  ar.NomorArsip,
			"nama":                   ar.NamaArsip,
			"uraian":                 ar.Uraian,
			"status":                 ar.StatusArsip,
			"unit":                   unit,
			"kategori":               kategori,
			"jenisName":              kategori,
			"tanggal":                tanggal,
			"tanggalRetensiBerakhir": retensi,
			"jumlah":                 ar.Jumlah,
			"satuan":                 ar.Satuan,
			"nilai":                  ar.NilaiAnggaran,
			"nomor_spm":              ar.NomorSPM,
			"berkas":                 ar.FilePath != "",
			"created":                ar.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":                ar.UpdatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return result
}

// GetBlockchainVerify runs the blockchain hash-chain verification.
func (a *App) GetBlockchainVerify() map[string]interface{} {
	if database.DB == nil {
		return map[string]interface{}{
			"total_blocks":          0,
			"invalid_blocks":        0,
			"invalid_block_numbers": []uint64{},
			"is_valid":              true,
		}
	}
	return (&services.BlockchainAuditService{}).VerifyChain()
}

// GetArsipGrowth returns archive creation growth per month (last N months).
func (a *App) GetArsipGrowth() []map[string]interface{} {
	if database.DB == nil {
		return []map[string]interface{}{}
	}
	return (&services.AnalyticsService{}).GetArsipGrowth(12)
}

// ListRoles returns system roles.
func (a *App) ListRoles() []map[string]interface{} {
	result := []map[string]interface{}{}
	if database.DB == nil {
		return result
	}
	if !a.CanDo("menu.roles") && !a.CanDo("role.manage") {
		return result
	}
	var roles []models.Role
	database.DB.Order("created_at desc").Find(&roles)
	for _, r := range roles {
		var count int64
		database.DB.Table("permission_role pr").
			Joins("JOIN permissions p ON p.id = pr.permission_id AND p.deleted_at IS NULL AND p.is_active = 1").
			Where("pr.role_id = ?", r.ID).Count(&count)
		builtin := false
		for _, n := range models.BuiltinRoleNames() {
			if n == r.Name {
				builtin = true
				break
			}
		}
		result = append(result, map[string]interface{}{
			"id":              r.ID,
			"name":            r.Name,
			"namaRole":        r.NamaRole,
			"keterangan":      r.Keterangan,
			"permissionCount": count,
			"isBuiltin":       builtin,
			"created":         r.CreatedAt.Format("2006-01-02 15:04:05"),
			"updated":         r.UpdatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return result
}

// klasifikasiBox menentukan kategori box RC dari isi arsipnya.
// "Murni" hanya bila SELURUH arsip di box berkategori sama; box dengan SPJ
// dan Non SPJ sekaligus masuk "campuran". Arsip belum terklasifikasi tidak
// membuat box menjadi murni.
func klasifikasiBox(total, spj, non int64) string {
	if total == 0 {
		return ""
	}
	if spj > 0 && non > 0 {
		return "campuran"
	}
	if spj == total {
		return "spj"
	}
	if non == total {
		return "non"
	}
	return ""
}

// GetDashboardExtras returns the remaining dashboard data:
// recent activities, digital-file stats, box inventory, and the 6-month
// archive growth forecast (linear regression over last 6 months).
func (a *App) GetDashboardExtras() map[string]interface{} {
	out := map[string]interface{}{}
	if database.DB == nil {
		out["error"] = "database not connected"
		return out
	}
	if cached, ok := a.getDashExtraCache(); ok {
		return cached
	}
	dashExtraMu.Lock()
	defer dashExtraMu.Unlock()
	if cached, ok := a.getDashExtraCache(); ok {
		return cached
	}
	db := database.DB

	var (
		logs   []models.ActivityLog
		totals struct {
			Total    int64
			WithFile int64
		}
		boxes []struct {
			Nama  string
			Total int64
			Spj   int64
			Non   int64
			Dig   int64
		}
		rows []struct {
			Month string
			Cnt   int64
		}
	)
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		// ── Recent activities ──
		db.Preload("User").Order("created_at desc").Limit(10).Find(&logs)
	}()
	go func() {
		defer wg.Done()
		// ── Digital file stats ──
		db.Raw(`SELECT COUNT(*) as total,
			SUM(CASE WHEN file_path IS NOT NULL AND TRIM(file_path) != '' THEN 1 ELSE 0 END) as with_file
		FROM arsip WHERE deleted_at IS NULL`).Scan(&totals)
	}()
	go func() {
		defer wg.Done()
		// ── Box stats (record center inventory) ──
		// Box = lokasi_arsips yang namanya mengandung "Box". Kategori dihitung
		// dari arsip di dalamnya memakai RELASI jenis_arsip_id (bukan teks
		// jenis_arsip yang bisa tertinggal dari migrasi lama).
		db.Raw(`
		SELECT l.nama_lokasi AS nama,
			COUNT(a.id) total,
			COALESCE(SUM(CASE WHEN j.kode_jenis = 'SPJ' THEN 1 ELSE 0 END), 0) spj,
			COALESCE(SUM(CASE WHEN j.kode_jenis IN ('NON_SPJ','Non SPJ') THEN 1 ELSE 0 END), 0) non,
			COALESCE(SUM(CASE WHEN a.file_path IS NOT NULL AND TRIM(a.file_path) != '' THEN 1 ELSE 0 END), 0) dig
		FROM lokasi_arsips l
		LEFT JOIN arsip a ON a.lokasi_arsip_id = l.id AND a.deleted_at IS NULL
		LEFT JOIN jenis_arsip j ON j.id = a.jenis_arsip_id
		WHERE l.deleted_at IS NULL
		GROUP BY l.id, l.nama_lokasi`).Scan(&boxes)
	}()
	go func() {
		defer wg.Done()
		// ── Forecast: 6-month linear regression on monthly archive growth ──
		db.Raw(`SELECT DATE_FORMAT(created_at, '%Y-%m') as month, COUNT(*) as cnt
		FROM arsip WHERE deleted_at IS NULL
		GROUP BY month ORDER BY month asc`).Scan(&rows)
	}()
	wg.Wait()

	act := make([]map[string]interface{}, len(logs))
	for i, lg := range logs {
		name := "Sistem"
		if lg.User != nil && lg.User.Name != "" {
			name = lg.User.Name
		}
		act[i] = map[string]interface{}{
			"userName":    name,
			"description": lg.Description,
			"action":      lg.Action,
			"createdAt":   lg.CreatedAt.Format("02 Jan 2006 15:04"),
		}
	}
	out["recentActivities"] = act

	pct := float64(0)
	if totals.Total > 0 {
		pct = float64(totals.WithFile) / float64(totals.Total) * 100
	}
	out["digitalFile"] = map[string]interface{}{
		"with":    totals.WithFile,
		"without": totals.Total - totals.WithFile,
		"percent": pct,
	}

	listAll := []string{}
	listMurniSpj := []string{}
	listMurniNonSpj := []string{}
	listCampuran := []string{}
	var totalBox, digitalBox int64
	for _, b := range boxes {
		if !strings.Contains(strings.ToUpper(b.Nama), "BOX") {
			continue
		}
		totalBox++
		listAll = append(listAll, b.Nama)
		if b.Dig > 0 {
			digitalBox++
		}
		switch klasifikasiBox(b.Total, b.Spj, b.Non) {
		case "spj":
			listMurniSpj = append(listMurniSpj, b.Nama)
		case "non":
			listMurniNonSpj = append(listMurniNonSpj, b.Nama)
		case "campuran":
			listCampuran = append(listCampuran, b.Nama)
		}
	}
	boxPct := float64(0)
	if totalBox > 0 {
		boxPct = float64(digitalBox) / float64(totalBox) * 100
	}
	out["boxStats"] = map[string]interface{}{
		"totalRcBoxes":     totalBox,
		"boxMurniSpj":      len(listMurniSpj),
		"boxMurniNonSpj":   len(listMurniNonSpj),
		"boxCampuran":      len(listCampuran),
		"rcDigitalPercent": boxPct,
		"listAll":          listAll,
		"listMurniSpj":     listMurniSpj,
		"listMurniNonSpj":  listMurniNonSpj,
		"listCampuran":     listCampuran,
	}
	counts := map[string]int64{}
	for _, r := range rows {
		counts[r.Month] = r.Cnt
	}
	// Build the last 6 observed months (zero-filled) then forecast 6 ahead.
	months := make([]string, 6)
	keys := make([]string, 6)
	now := time.Now()
	base := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	observed := make([]float64, 6)
	for i := 5; i >= 0; i-- {
		t := base.AddDate(0, -(i), 0)
		keys[5-i] = t.Format("2006-01")
		months[5-i] = t.Format("Jan '06")
		observed[5-i] = float64(counts[keys[5-i]])
	}
	// least squares on observed months
	n := float64(6)
	sx, sy, sxy, sx2 := float64(0), float64(0), float64(0), float64(0)
	for i, y := range observed {
		x := float64(i)
		sx += x
		sy += y
		sxy += x * y
		sx2 += x * x
	}
	den := n*sx2 - sx*sx
	slope, intercept := float64(0), float64(sy/n)
	if den != 0 {
		slope = (n*sxy - sx*sy) / den
		intercept = (sy - slope*sx) / n
	}
	forecast := make([]map[string]interface{}, 6)
	for i := 0; i < 6; i++ {
		t := base.AddDate(0, i+1, 0)
		v := intercept + slope*float64(6+i)
		if v < 0 {
			v = 0
		}
		forecast[i] = map[string]interface{}{
			"month":          t.Format("Jan '06"),
			"predictedCount": int64(v + 0.5),
		}
	}
	out["forecast"] = forecast
	out["observed"] = observed

	a.setDashExtraCache(out)
	return out
}
