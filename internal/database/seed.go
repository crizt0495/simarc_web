package database

import (
	"log"
	"time"

	"arsippro/internal/models"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// Seed creates default data if tables are empty
func Seed() {
	seedRoles()
	SeedPermissions()
	seedAdmin()
	seedLokasiRakA()
}

// SeedIfNeeded memastikan peran, katalog izin, dan akun admin bawaan selalu
// tersedia. Seluruh fungsi seed bersifat idempoten dan TIDAK pernah menimpa
// password atau penyesuaian hak akses yang sudah dibuat pengguna.
func SeedIfNeeded() {
	seedRoles()
	SeedPermissions()
	seedAdmin()
	seedLokasiRakA()
}

// HasUsers reports whether the local database already holds at least one user.
// It lets a freshly installed computer decide between seeding its own baseline
// (first node, hub still empty) and pulling the baseline from a hub that is
// already in use — seeding when the hub already has data would create duplicate
// roles, users and locations that then propagate to every other computer.
func HasUsers() bool {
	if DB == nil {
		return false
	}
	var n int64
	if err := DB.Model(&models.User{}).Count(&n).Error; err != nil {
		return false
	}
	return n > 0
}

func seedRoles() {
	defs := []models.Role{
		{Name: "Admin", NamaRole: "Administrator", Keterangan: "Administrator dengan akses penuh"},
		{Name: "Petugas", NamaRole: "Petugas", Keterangan: "Petugas pengarsipan"},
		{Name: "Arsiparis", NamaRole: "Arsiparis", Keterangan: "Arsiparis"},
		{Name: "Pimpinan", NamaRole: "Pimpinan", Keterangan: "Pimpinan"},
		{Name: "Staff", NamaRole: "Staff", Keterangan: "Staff pengarsipan"},
		{Name: "Viewer", NamaRole: "Viewer", Keterangan: "Hanya bisa melihat"},
		{Name: "User", NamaRole: "User", Keterangan: "Pengguna standar"},
	}

	// Satu query untuk seluruh role bawaan (termasuk yang pernah dihapus).
	// Versi lama menembak SELECT dua kali per role pada setiap startup.
	type roleRow struct {
		ID        string     `gorm:"column:id"`
		Name      string     `gorm:"column:name"`
		DeletedAt *time.Time `gorm:"column:deleted_at"`
	}
	names := make([]string, len(defs))
	for i, def := range defs {
		names[i] = def.Name
	}
	var rows []roleRow
	if err := DB.Unscoped().Raw(`SELECT id, name, deleted_at FROM roles WHERE name IN ?`, names).
		Scan(&rows).Error; err != nil {
		log.Printf("[SEED] Gagal membaca role: %v", err)
		return
	}
	byName := make(map[string]roleRow, len(rows))
	for _, r := range rows {
		current, ok := byName[r.Name]
		// Role aktif lebih diutamakan; baris terhapus hanya dipulihkan bila
		// memang tidak ada role aktif dengan nama tersebut.
		if !ok || (current.DeletedAt != nil && r.DeletedAt == nil) {
			byName[r.Name] = r
		}
	}

	var restore []string
	var creates []models.Role
	for _, def := range defs {
		existing, ok := byName[def.Name]
		if ok {
			if existing.DeletedAt != nil {
				restore = append(restore, existing.ID)
			}
			continue
		}
		def.ID = uuid.NewString()
		creates = append(creates, def)
	}

	if len(restore) > 0 {
		if err := DB.Model(&models.Role{}).Unscoped().
			Where("id IN ?", restore).Update("deleted_at", nil).Error; err != nil {
			log.Printf("[SEED] Gagal memulihkan role: %v", err)
		}
	}
	created := 0
	for i := range creates {
		if err := DB.Create(&creates[i]).Error; err != nil {
			log.Printf("[SEED] Gagal membuat role %s: %v", creates[i].Name, err)
			continue
		}
		created++
	}
	if created > 0 {
		log.Printf("[SEED] %d role bawaan dibuat", created)
	}
}

func seedAdmin() {
	// Ensure admin user exists. Unscoped juga mengenali akun yang pernah
	// dihapus agar tidak bentrok dengan unique index username.
	var existing models.User
	result := DB.Unscoped().Where("username = ?", "admin").First(&existing)
	if result.Error == nil {
		if existing.DeletedAt.Valid {
			DB.Model(&models.User{}).Unscoped().Where("id = ?", existing.ID).
				Update("deleted_at", nil)
			log.Println("[SEED] Akun admin bawaan dipulihkan")
		}
		// Admin sudah ada — password tidak pernah ditimpa di sini.
		return
	}

	// Hash bcrypt hanya dibuat saat akun benar-benar perlu dibuat; hashing
	// ~100 ms di setiap startup sebelumnya ikut menunda tampilnya data.
	hashed, err := bcrypt.GenerateFromPassword([]byte("admin"), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("Failed to hash password: %v", err)
		return
	}

	// Find Admin role
	var adminRole models.Role
	if err := DB.Where("name = ?", "Admin").First(&adminRole).Error; err != nil {
		log.Println("Admin role not found, skipping user seed")
		return
	}

	user := models.User{
		ID:       uuid.New().String(),
		Username: "admin",
		Name:     "Administrator",
		Password: string(hashed),
		RoleID:   adminRole.ID,
		IsActive: true,
	}
	if err := DB.Create(&user).Error; err != nil {
		log.Printf("[SEED] Gagal membuat akun admin bawaan: %v", err)
		return
	}
	log.Println("[SEED] Akun admin bawaan dibuat")
}

func seedLokasiRakA() {
	// Create the main Record Center location only when it is missing. A single
	// COUNT is enough for the common case (already exists) and avoids the
	// SELECT + UPDATE that previously ran on every boot.
	var n int64
	if err := DB.Model(&models.LokasiArsip{}).Where("nama_lokasi = ?", "Record Center").Count(&n).Error; err != nil || n > 0 {
		return
	}
	upsertLokasi("Record Center", "Rak A")
}

func upsertLokasi(namaLokasi, deskripsi string) {
	var existing models.LokasiArsip
	result := DB.Where("nama_lokasi = ?", namaLokasi).First(&existing)
	if result.Error != nil {
		DB.Create(&models.LokasiArsip{
			ID:         uuid.New().String(),
			NamaLokasi: namaLokasi,
			Deskripsi:  deskripsi,
			IsActive:   true,
		})
		log.Printf("[SEED] Lokasi arsip \"%s\" dibuat dengan deskripsi \"%s\"", namaLokasi, deskripsi)
	} else {
		DB.Model(&existing).Update("deskripsi", deskripsi)
		log.Printf("[SEED] Lokasi arsip \"%s\" diperbarui dengan deskripsi \"%s\"", namaLokasi, deskripsi)
	}
}
