package models

import "strings"

// PermissionDefinition adalah satu izin bawaan yang dikenal aplikasi.
// Name adalah kunci stabil di database; Label dipakai di antarmuka.
type PermissionDefinition struct {
	Name           string
	Label          string
	Module         string
	MenuIdentifier string
	Description    string
}

// MenuPermissionName mengubah identifier menu (mis. "laporan/arsip") menjadi
// kunci izin yang stabil ("menu.laporan.arsip"). Frontend memakai aturan yang
// sama supaya filter sidebar dan backend selalu sepakat.
func MenuPermissionName(ident string) string {
	ident = strings.TrimSpace(ident)
	ident = strings.Trim(ident, "/")
	ident = strings.ReplaceAll(ident, "/", ".")
	if ident == "" {
		return "menu.dashboard"
	}
	return "menu." + strings.ToLower(ident)
}

// NormalizePermissionName merapikan nama izin yang dimasukkan pengguna.
func NormalizePermissionName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, " ", ".")
	name = strings.ReplaceAll(name, "/", ".")
	for strings.Contains(name, "..") {
		name = strings.ReplaceAll(name, "..", ".")
	}
	return strings.Trim(name, ".")
}

// BuiltinPermissions adalah katalog izin bawaan SIMARC. Izin menu mengikuti
// identifier navigasi; izin aksi melindungi operasi yang mengubah data.
func BuiltinPermissions() []PermissionDefinition {
	menus := []struct {
		ident  string
		label  string
		module string
	}{
		{"dashboard", "Dashboard Utama", "Dashboard"},
		{"advanced/dashboard", "Analitik Lanjutan", "Dashboard"},
		{"public-search", "Cari Arsip (Publik)", "Dashboard"},
		{"arsip", "Daftar Arsip", "Manajemen Arsip"},
		{"pemberkasan", "Pemberkasan", "Manajemen Arsip"},
		{"arsip/pemindahan", "Pemindahan Arsip", "Manajemen Arsip"},
		{"pemusnahan", "Pemusnahan Arsip", "Manajemen Arsip"},
		{"peminjaman/create", "Permohonan Pinjam", "Layanan"},
		{"peminjaman", "Daftar Peminjaman", "Layanan"},
		{"unit-kerja", "Unit Kerja", "Master Data"},
		{"lokasi-arsip", "Lokasi Arsip", "Master Data"},
		{"users", "Petugas", "Master Data"},
		{"kode-klasifikasi", "Kode Klasifikasi", "Master Data"},
		{"jenis-arsip", "Jenis Arsip", "Master Data"},
		{"search", "Pencarian Arsip", "Laporan"},
		{"laporan", "Dashboard Laporan", "Laporan"},
		{"laporan/arsip", "Laporan Arsip", "Laporan"},
		{"laporan/digital", "Arsip Digital", "Laporan"},
		{"laporan/pemberkasan", "Laporan Pemberkasan", "Laporan"},
		{"laporan/lokasi", "Laporan per Lokasi", "Laporan"},
		{"laporan/klasifikasi", "Laporan Klasifikasi", "Laporan"},
		{"laporan/retensi", "Laporan Retensi", "Laporan"},
		{"laporan/pemusnahan", "Laporan Pemusnahan", "Laporan"},
		{"laporan/aktivitas", "Log Aktivitas", "Laporan"},
		{"laporan/statistik", "Statistik", "Laporan"},
		{"monitoring/retensi", "Monitoring Retensi", "Monitoring"},
		{"jadwal-retensi", "Jadwal Retensi", "Monitoring"},
		{"disposal", "Dashboard Penyusutan", "Monitoring"},
		{"roles", "Manajemen Role", "Administrasi"},
		{"permissions", "Daftar Izin", "Administrasi"},
		{"pengaturan", "Pengaturan", "Administrasi"},
		{"backup", "Backup & Restore", "Administrasi"},
		{"advanced/integrations", "Integrasi Google Sheet", "Administrasi"},
		{"advanced/qrcode", "QR Code Arsip", "Administrasi"},
		{"advanced/import-export", "Import / Export", "Administrasi"},
		{"blockchain", "Blockchain Audit", "Administrasi"},
		{"sinkronisasi", "Sinkronisasi Database", "Administrasi"},
		{"profil", "Profil Saya", "Pengguna"},
	}

	defs := make([]PermissionDefinition, 0, len(menus)+16)
	for _, m := range menus {
		defs = append(defs, PermissionDefinition{
			Name:           MenuPermissionName(m.ident),
			Label:          m.label,
			Module:         m.module,
			MenuIdentifier: m.ident,
			Description:    "Membuka menu " + m.label,
		})
	}

	actions := []PermissionDefinition{
		{"arsip.create", "Tambah Arsip", "Manajemen Arsip", "", "Membuat arsip baru"},
		{"arsip.update", "Ubah Arsip", "Manajemen Arsip", "", "Mengubah data arsip"},
		{"arsip.delete", "Hapus Arsip", "Manajemen Arsip", "", "Menghapus arsip"},
		{"arsip.import", "Import Arsip", "Manajemen Arsip", "", "Import arsip dari CSV"},
		{"arsip.export", "Export Arsip", "Manajemen Arsip", "", "Export arsip ke CSV"},
		{"arsip.digital.manage", "Kelola Arsip Digital", "Manajemen Arsip", "", "Mengunggah/menghapus berkas digital"},
		{"arsip.move", "Pindah Arsip", "Manajemen Arsip", "", "Memindahkan arsip antar lokasi"},
		{"pemberkasan.manage", "Kelola Pemberkasan", "Manajemen Arsip", "", "Membuat, mengubah, dan menghapus berkas"},
		{"peminjaman.manage", "Kelola Peminjaman", "Layanan", "", "Memproses permohonan dan status pinjam"},
		{"pemusnahan.manage", "Kelola Pemusnahan", "Manajemen Arsip", "", "Membuat dan memproses pemusnahan"},
		{"retensi.manage", "Kelola Retensi", "Monitoring", "", "Membuat, memproses, dan menghapus jadwal retensi"},
		{"master.manage", "Kelola Master Data", "Master Data", "", "Mengubah unit kerja, lokasi, klasifikasi, dan jenis arsip"},
		{"user.manage", "Kelola Petugas", "Administrasi", "", "Menambah, mengubah, dan menghapus pengguna"},
		{"role.manage", "Kelola Role", "Administrasi", "", "Membuat, mengubah, dan menghapus role"},
		{"permission.manage", "Kelola Izin", "Administrasi", "", "Membuat, mengubah, dan menghapus izin"},
		{"settings.manage", "Ubah Pengaturan", "Administrasi", "", "Menyimpan pengaturan aplikasi"},
		{"backup.manage", "Backup & Restore", "Administrasi", "", "Menjalankan backup dan restore database"},
		{"sync.manage", "Jalankan Sinkronisasi", "Administrasi", "", "Memaksa sinkronisasi ke hub"},
	}
	return append(defs, actions...)
}

// BuiltinRoleNames adalah role yang dibuat otomatis pada database baru.
func BuiltinRoleNames() []string {
	return []string{"Admin", "Petugas", "Arsiparis", "Pimpinan", "Staff", "Viewer", "User"}
}

// IsBuiltinPermissionName melindungi izin katalog agar tidak bisa dihapus.
// Izin bawaan cukup dinonaktifkan bila tidak dipakai.
func IsBuiltinPermissionName(name string) bool {
	for _, d := range BuiltinPermissions() {
		if d.Name == NormalizePermissionName(name) {
			return true
		}
	}
	return false
}

// DefaultPermissionNamesForRole mengembalikan hak awal untuk role bawaan.
// Hanya dipakai saat role belum punya izin sama sekali (database lama), sehingga
// penyesuaian admin terhadap role tidak akan ditimpa setiap startup.
func DefaultPermissionNamesForRole(role string) []string {
	all := BuiltinPermissions()
	names := make([]string, 0, len(all))
	readMenus := make([]string, 0, len(all))
	for _, d := range all {
		if d.Name == "menu.roles" || d.Name == "menu.permissions" ||
			d.Name == "menu.pengaturan" || d.Name == "menu.backup" ||
			d.Name == "menu.sinkronisasi" || d.Name == "menu.advanced.import-export" {
			continue
		}
		if strings.HasPrefix(d.Name, "menu.") {
			readMenus = append(readMenus, d.Name)
		}
	}

	switch role {
	case "Admin":
		for _, d := range all {
			names = append(names, d.Name)
		}
		return names
	case "Pimpinan", "Viewer":
		return readMenus
	case "User":
		return append(append([]string{}, readMenus...), "arsip.create", "arsip.update", "peminjaman.manage")
	case "Staff":
		return append(append([]string{}, readMenus...), "arsip.create", "arsip.update", "arsip.export", "peminjaman.manage", "master.manage")
	case "Petugas":
		return append(append([]string{}, readMenus...),
			"arsip.create", "arsip.update", "arsip.delete", "arsip.export", "arsip.import",
			"arsip.digital.manage", "arsip.move", "pemberkasan.manage", "peminjaman.manage",
			"pemusnahan.manage", "retensi.manage", "master.manage")
	case "Arsiparis":
		return append(append([]string{}, readMenus...),
			"arsip.create", "arsip.update", "arsip.delete", "arsip.export", "arsip.import",
			"arsip.digital.manage", "arsip.move", "pemberkasan.manage", "peminjaman.manage",
			"pemusnahan.manage", "retensi.manage", "master.manage")
	default:
		return []string{}
	}
}
