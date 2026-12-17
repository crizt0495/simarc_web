package main

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"

	"arsippro/internal/config"
	"arsippro/internal/database"
	"arsippro/internal/models"
	"arsippro/internal/services"
)

// Berkas ini berisi operasi yang dipakai versi web (Vercel) tetapi tetap
// tersedia di desktop. Semuanya menghasilkan data di memori atau memakai
// parameter eksplisit — tidak pernah membuka dialog OS.

// SetSessionUser memasang identitas sesi untuk App yang dibuat per permintaan
// HTTP. Profil diisi ulang dari database agar GetProfile/akses izin akurat.
func (a *App) SetSessionUser(id string) {
	a.currentUserID = strings.TrimSpace(id)
	if a.currentUserID == "" {
		a.currentProfile = nil
		return
	}
	a.syncSessionUser(a.currentUserID)
}

// ── CSV ─────────────────────────────────────────────────────────────────────

var arsipCSVHeader = []string{"nomor", "nama", "uraian", "status", "kode_klasifikasi", "unit_kerja", "kategori", "lokasi", "tanggal", "jumlah", "satuan", "nilai", "nomor_spm"}

func buildArsipCSV(rows []map[string]interface{}) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(arsipCSVHeader); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if err := w.Write([]string{
			fmt.Sprint(r["nomor"]), fmt.Sprint(r["nama"]), fmt.Sprint(r["uraian"]),
			fmt.Sprint(r["status"]), fmt.Sprint(r["kodeKlasifikasiTxt"]), fmt.Sprint(r["unit"]),
			fmt.Sprint(r["kategori"]), fmt.Sprint(r["lokasi"]), fmt.Sprint(r["tanggal"]),
			fmt.Sprint(r["jumlah"]), fmt.Sprint(r["satuan"]), fmt.Sprint(r["nilai"]), fmt.Sprint(r["nomor_spm"]),
		}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportArsipCSVText mengembalikan isi CSV tanpa membuka dialog simpan.
func (a *App) ExportArsipCSVText() (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("arsip.export"); err != nil {
		return nil, err
	}
	rows := a.ListArsipDetail()
	data, err := buildArsipCSV(rows)
	if err != nil {
		return nil, err
	}
	name := fmt.Sprintf("arsip_%s.csv", time.Now().Format("20060102_150405"))
	a.writeActivity("export_arsip", "Export arsip ke CSV: "+name, "arsip", "")
	return map[string]interface{}{
		"filename": name,
		"content":  string(data),
		"rows":     len(rows),
		"size":     len(data),
	}, nil
}

func (a *App) importArsipCSV(r io.Reader) (map[string]interface{}, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("gagal membaca CSV: %v", err)
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("file CSV kosong")
	}
	header := map[string]int{}
	for i, h := range records[0] {
		header[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(row []string, key string) string {
		if i, ok := header[key]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	imported, skipped := 0, 0
	errs := []string{}
	for line, row := range records[1:] {
		nama := get(row, "nama")
		if nama == "" {
			skipped++
			continue
		}
		kelasID := a.resolveKodeKlasifikasi(get(row, "kode_klasifikasi"))
		unitID := a.resolveUnitKerja(get(row, "unit_kerja"))
		if kelasID == "" || unitID == "" {
			skipped++
			errs = append(errs, fmt.Sprintf("baris %d: kode klasifikasi/unit kerja tidak ditemukan", line+2))
			continue
		}
		in := map[string]interface{}{
			"nomor": get(row, "nomor"), "nama": nama, "uraian": get(row, "uraian"),
			"status": get(row, "status"), "kodeKlasifikasiId": kelasID, "unitKerjaId": unitID,
			"lokasiArsipId": a.resolveLokasi(get(row, "lokasi")),
			"jenisArsipId":  a.resolveJenis(get(row, "kategori")),
			"tanggalDibuat": get(row, "tanggal"), "jumlah": get(row, "jumlah"),
			"satuan": get(row, "satuan"), "nilaiAnggaran": get(row, "nilai"),
			"nomorSPM": get(row, "nomor_spm"),
		}
		if _, err := a.CreateArsipFull(in); err != nil {
			skipped++
			errs = append(errs, fmt.Sprintf("baris %d: %v", line+2, err))
			continue
		}
		imported++
	}
	a.writeActivity("import_arsip", fmt.Sprintf("Import CSV: %d arsip masuk, %d dilewati", imported, skipped), "arsip", "")
	out := map[string]interface{}{"imported": imported, "skipped": skipped, "errors": errs}
	if len(errs) > 20 {
		out["errors"] = errs[:20]
	}
	return out, nil
}

// ImportArsipCSVText mengimpor CSV yang dikirim browser sebagai teks.
func (a *App) ImportArsipCSVText(content string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("arsip.import"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(content) == "" {
		return map[string]interface{}{"cancelled": true}, nil
	}
	return a.importArsipCSV(strings.NewReader(content))
}

// ── Backup / restore ────────────────────────────────────────────────────────

// CreateBackupText membuat dump SQL dan mengembalikannya sebagai teks.
func (a *App) CreateBackupText() (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("backup.manage"); err != nil {
		return nil, err
	}
	data, err := services.ExportDatabaseAsSQL()
	if err != nil {
		return nil, err
	}
	name := fmt.Sprintf("simarc_backup_%s.sql", time.Now().Format("2006-01-02_150405"))
	now := time.Now()
	_ = database.DB.Create(&models.BackupLog{
		ID:          uuid.NewString(),
		FileName:    name,
		FilePath:    name,
		FileSize:    int64(len(data)),
		BackupType:  "database",
		Status:      "success",
		CompletedAt: &now,
		Notes:       "Backup manual dari menu Backup & Restore (web)",
	}).Error
	a.writeActivity("backup_database", "Membuat backup database: "+name, "backup", "")
	return map[string]interface{}{
		"filename": name,
		"content":  string(data),
		"size":     len(data),
	}, nil
}

// RestoreBackupText memulihkan database dari isi berkas SQL (base64).
func (a *App) RestoreBackupText(dataBase64 string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("backup.manage"); err != nil {
		return nil, err
	}
	dataBase64 = strings.TrimSpace(dataBase64)
	if dataBase64 == "" {
		return map[string]interface{}{"cancelled": true}, nil
	}
	if idx := strings.Index(dataBase64, ","); idx >= 0 && strings.HasPrefix(dataBase64, "data:") {
		dataBase64 = dataBase64[idx+1:]
	}
	data, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return nil, fmt.Errorf("berkas backup tidak valid: %v", err)
	}

	cfg := mysqlDriver.NewConfig()
	cfg.User = config.App.DBUser
	cfg.Passwd = config.App.DBPass
	cfg.Net = "tcp"
	cfg.Addr = config.App.DBHost + ":" + config.App.DBPort
	cfg.DBName = config.App.DBName
	cfg.ParseTime = true
	cfg.MultiStatements = true
	if mode := config.NormalizeMySQLTLS(config.App.DBTLS); mode != "" {
		cfg.TLSConfig = mode
	}
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if _, err := db.Exec(string(data)); err != nil {
		return nil, fmt.Errorf("restore gagal: %v", err)
	}
	a.invalidateMasterCache()
	a.writeActivity("restore_database", "Restore database dari berkas unggahan web", "backup", "")
	return map[string]interface{}{"size": len(data), "restartRequired": true}, nil
}

// ── Berkas digital ──────────────────────────────────────────────────────────

// GetArsipDigitalLink mengembalikan tautan yang dapat dibuka browser.
func (a *App) GetArsipDigitalLink(arsipID string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	arsipID = strings.TrimSpace(arsipID)
	if arsipID == "" {
		return nil, fmt.Errorf("id arsip kosong")
	}
	var ar models.Arsip
	if err := database.DB.First(&ar, "id = ?", arsipID).Error; err != nil {
		return nil, fmt.Errorf("arsip tidak ditemukan")
	}
	ref := strings.TrimSpace(ar.FilePath)
	if ref == "" {
		return nil, fmt.Errorf("arsip belum memiliki berkas digital")
	}
	filename := filepath.Base(ref)
	out := map[string]interface{}{
		"filename":    filename,
		"contentType": services.DigitalContentType(filename),
		"path":        ref,
	}
	if services.IsCloudDigitalRef(ref) {
		url, err := services.PresignDigitalCloud(ref, 15*time.Minute)
		if err != nil {
			return nil, err
		}
		out["url"] = url
		out["expiresIn"] = 900
		return out, nil
	}
	// Berkas lokal: sediakan endpoint API yang membaca berkas dari disk.
	out["url"] = "/api/digital/" + arsipID
	return out, nil
}

// readArsipDigital membaca isi berkas digital arsip untuk disajikan oleh
// endpoint /api/digital/{id}. Berkas cloud diunduh lebih dulu ke folder
// sementara; berkas lokal dibaca langsung dari disk.
func (a *App) readArsipDigital(arsipID string) (data []byte, filename, contentType string, err error) {
	if database.DB == nil {
		return nil, "", "", fmt.Errorf("database belum siap")
	}
	arsipID = strings.TrimSpace(arsipID)
	if arsipID == "" {
		return nil, "", "", fmt.Errorf("id arsip kosong")
	}
	var ar models.Arsip
	if err := database.DB.First(&ar, "id = ?", arsipID).Error; err != nil {
		return nil, "", "", fmt.Errorf("arsip tidak ditemukan")
	}
	ref := strings.TrimSpace(ar.FilePath)
	if ref == "" {
		return nil, "", "", fmt.Errorf("arsip belum memiliki berkas digital")
	}
	filename = filepath.Base(ref)
	contentType = services.DigitalContentType(filename)
	local := ref
	if services.IsCloudDigitalRef(ref) {
		p, ferr := services.FetchDigitalCloudAny(ref)
		if ferr != nil {
			return nil, "", "", ferr
		}
		local = p
		defer func() { _ = os.Remove(p) }()
	} else {
		resolved, rerr := resolveLocalDigitalPath(ref)
		if rerr != nil {
			return nil, "", "", rerr
		}
		local = resolved
	}
	data, err = os.ReadFile(local)
	if err != nil {
		return nil, "", "", fmt.Errorf("berkas digital tidak dapat dibaca: %v", err)
	}
	return data, filename, contentType, nil
}

// resolveLocalDigitalPath mencari lokasi berkas digital lokal.
// Berkas yang diunggah sebelum integrasi cloud dapat tersimpan sebagai path
// relatif (mis. storage/app/uploads/...) atau di folder digital perangkat lain.
// Untuk kasus itu kita kembalikan pesan yang jelas agar pengguna tahu harus
// mengunggah ulang / mengatur penyimpanan cloud.
func resolveLocalDigitalPath(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("arsip belum memiliki berkas digital")
	}
	candidates := []string{ref}
	if !filepath.IsAbs(ref) {
		if cwd, err := os.Getwd(); err == nil {
			candidates = append(candidates, filepath.Join(cwd, ref))
		}
		candidates = append(candidates, filepath.Join(config.StorageDir(), strings.TrimPrefix(ref, "storage/")))
	}
	seen := map[string]bool{}
	for _, c := range candidates {
		c = filepath.Clean(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("berkas digital tidak ditemukan di server. Berkas ini kemungkinan disimpan di perangkat lain atau penyimpanan lokal server tidak permanen. Unggah ulang berkas, atau atur Object Storage (S3) pada menu Integrasi agar berkas tersimpan aman")
}

// PrepareArsipDigitalUpload membuat URL unggah langsung ke object storage
// (S3-compatible). Bila object storage belum siap, pemanggil dapat memakai
// UploadArsipDigitalData sebagai alternatif.
func (a *App) PrepareArsipDigitalUpload(arsipID, filename string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("arsip.digital.manage"); err != nil {
		return nil, err
	}
	arsipID = strings.TrimSpace(arsipID)
	filename = filepath.Base(strings.TrimSpace(filename))
	if arsipID == "" || filename == "" || filename == "." {
		return nil, fmt.Errorf("id arsip dan nama berkas wajib diisi")
	}
	var ar models.Arsip
	if err := database.DB.First(&ar, "id = ?", arsipID).Error; err != nil {
		return nil, fmt.Errorf("arsip tidak ditemukan")
	}
	ref, url, err := services.PresignDigitalCloudPut(arsipID, filename, 15*time.Minute)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"ref":         ref,
		"uploadURL":   url,
		"filename":    filename,
		"contentType": services.DigitalContentType(filename),
		"expiresIn":   900,
		"maxSize":     50 << 20,
		"storage":     "s3",
		"cloudReady":  true,
	}, nil
}

// FinalizeArsipDigitalUpload menyimpan referensi berkas yang sudah diunggah
// langsung ke object storage.
func (a *App) FinalizeArsipDigitalUpload(arsipID, filename, ref string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("arsip.digital.manage"); err != nil {
		return nil, err
	}
	arsipID = strings.TrimSpace(arsipID)
	filename = filepath.Base(strings.TrimSpace(filename))
	ref = strings.TrimSpace(ref)
	if arsipID == "" || ref == "" {
		return nil, fmt.Errorf("referensi berkas tidak lengkap")
	}
	if !services.IsCloudDigitalRef(ref) {
		return nil, fmt.Errorf("referensi berkas harus berupa object storage cloud")
	}
	var ar models.Arsip
	if err := database.DB.First(&ar, "id = ?", arsipID).Error; err != nil {
		return nil, fmt.Errorf("arsip tidak ditemukan")
	}
	if err := database.DB.Model(&models.Arsip{}).Where("id = ?", arsipID).
		Update("file_path", ref).Error; err != nil {
		return nil, err
	}
	a.invalidateMasterCache()
	a.writeActivity("upload_digital", "Upload berkas digital: "+filename, "arsip", arsipID)
	return map[string]interface{}{"path": ref, "filename": filename, "success": true}, nil
}

// ExtractOcrData mengekstrak teks dari data gambar yang dikirim browser.
// Layanan OCR server membutuhkan biner tesseract; pesan galatnya jelas bila
// deployment tidak menyediakannya (mis. Vercel).
func (a *App) ExtractOcrData(filename, dataBase64 string) (map[string]interface{}, error) {
	dataBase64 = strings.TrimSpace(dataBase64)
	if dataBase64 == "" {
		return map[string]interface{}{"cancelled": true}, nil
	}
	if idx := strings.Index(dataBase64, ","); idx >= 0 && strings.HasPrefix(dataBase64, "data:") {
		dataBase64 = dataBase64[idx+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return nil, fmt.Errorf("data gambar tidak valid: %v", err)
	}
	if filename == "" {
		filename = "ocr-gambar"
	}
	filename = filepath.Base(filename)
	tmp, err := os.CreateTemp("", "simarc-ocr-*"+filepath.Ext(filename))
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	text, err := (&services.OcrService{}).ExtractText(tmpName, "ind+eng")
	if err != nil {
		return nil, err
	}
	if database.DB != nil {
		_ = database.DB.Create(&models.OcrLog{
			FileName:      filename,
			Status:        "success",
			ExtractedText: text,
		}).Error
	}
	a.writeActivity("ocr", "OCR berkas "+filename, "ocr", "")
	return map[string]interface{}{
		"file":    filename,
		"text":    text,
		"chars":   len(text),
		"words":   len(strings.Fields(text)),
		"success": true,
	}, nil
}
