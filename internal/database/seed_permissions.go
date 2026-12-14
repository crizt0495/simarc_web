package database

import (
	"log"
	"strings"
	"time"

	"arsippro/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SeedPermissions menyelaraskan katalog izin bawaan dan memberikan hak awal
// pada role bawaan yang belum memiliki izin sama sekali. Aman diulang: izin
// yang sudah ada tidak ditimpa (label/status buatan admin dipertahankan), dan
// grant hanya dibuat untuk role dengan 0 izin.
//
// Semua data pembanding diambil dengan beberapa query agregat (bukan satu
// query per izin/role). Versi lama melakukan ~60+ round-trip berurutan ke
// TiDB Cloud setiap aplikasi dibuka — penyebab utama loading awal lambat.
func SeedPermissions() (created int, granted int) {
	if DB == nil {
		return 0, 0
	}
	if err := EnsureAccessControlSchema(); err != nil {
		log.Println("[SEED] Gagal menyiapkan skema hak akses:", err)
		return 0, 0
	}

	type permSeedRow struct {
		ID             string     `gorm:"column:id"`
		Name           string     `gorm:"column:name"`
		Label          string     `gorm:"column:label"`
		Module         string     `gorm:"column:module"`
		Description    string     `gorm:"column:description"`
		MenuIdentifier string     `gorm:"column:menu_identifier"`
		IsActive       bool       `gorm:"column:is_active"`
		DeletedAt      *time.Time `gorm:"column:deleted_at"`
	}
	var perms []permSeedRow
	if err := DB.Raw(`SELECT id, name, label, module, description, menu_identifier, is_active, deleted_at
		FROM permissions`).Scan(&perms).Error; err != nil {
		log.Println("[SEED] Gagal membaca katalog izin:", err)
		return 0, 0
	}

	// Nama izin unik; bila ada duplikat lama, baris pertama yang dipakai
	// (sama seperti LIMIT 1 pada query sebelumnya).
	permByName := make(map[string]permSeedRow, len(perms))
	for _, p := range perms {
		if _, ok := permByName[p.Name]; ok {
			continue
		}
		permByName[p.Name] = p
	}

	type pendingInsert struct {
		id, name, label, module, description, menu string
	}
	type pendingUpdate struct {
		id      string
		updates map[string]interface{}
	}
	var inserts []pendingInsert
	var updates []pendingUpdate

	for _, def := range models.BuiltinPermissions() {
		name := models.NormalizePermissionName(def.Name)
		if existing, ok := permByName[name]; ok {
			// Hanya lengkapi kolom kosong dan pulihkan baris yang dihapus.
			// Label, modul, keterangan, dan status yang sudah diatur admin
			// tidak boleh berubah setiap aplikasi dibuka.
			u := map[string]interface{}{}
			if existing.DeletedAt != nil {
				u["deleted_at"] = nil
			}
			if existing.Label == "" {
				u["label"] = def.Label
			}
			if existing.Module == "" {
				u["module"] = def.Module
			}
			if existing.Description == "" {
				u["description"] = def.Description
			}
			if existing.MenuIdentifier == "" {
				u["menu_identifier"] = def.MenuIdentifier
			}
			if len(u) > 0 {
				updates = append(updates, pendingUpdate{id: existing.ID, updates: u})
			}
			continue
		}
		id := uuid.NewString()
		inserts = append(inserts, pendingInsert{
			id: id, name: name, label: def.Label, module: def.Module,
			description: def.Description, menu: def.MenuIdentifier,
		})
		// Izin baru juga harus bisa dipakai untuk grant default di bawah.
		permByName[name] = permSeedRow{ID: id, Name: name, IsActive: true}
		created++
	}

	type roleSeedRow struct {
		ID                 string     `gorm:"column:id"`
		Name               string     `gorm:"column:name"`
		PermissionSeededAt *time.Time `gorm:"column:permission_seeded_at"`
	}
	var roles []roleSeedRow
	if err := DB.Raw(`SELECT id, name, permission_seeded_at
		FROM roles WHERE deleted_at IS NULL`).Scan(&roles).Error; err != nil {
		log.Println("[SEED] Gagal membaca role:", err)
		return created, 0
	}
	roleByName := make(map[string]roleSeedRow, len(roles))
	for _, r := range roles {
		if _, ok := roleByName[r.Name]; !ok {
			roleByName[r.Name] = r
		}
	}

	type roleGrantCount struct {
		RoleID string `gorm:"column:role_id"`
		N      int64  `gorm:"column:n"`
	}
	var counts []roleGrantCount
	if err := DB.Raw(`SELECT role_id, COUNT(*) AS n FROM permission_role GROUP BY role_id`).Scan(&counts).Error; err != nil {
		log.Println("[SEED] Gagal menghitung grant role:", err)
		return created, 0
	}
	countByRole := make(map[string]int64, len(counts))
	for _, c := range counts {
		countByRole[c.RoleID] = c.N
	}

	type grantRow struct {
		id, permissionID, roleID string
	}
	var grants []grantRow
	var markSeeded []string

	for _, roleName := range models.BuiltinRoleNames() {
		role, ok := roleByName[roleName]
		if !ok {
			continue
		}
		if countByRole[role.ID] > 0 {
			if role.PermissionSeededAt == nil {
				markSeeded = append(markSeeded, role.ID)
			}
			continue
		}
		// Role yang memang sengaja dikosongkan admin tidak boleh diberi
		// hak awal lagi saat aplikasi dibuka ulang.
		if role.PermissionSeededAt != nil {
			continue
		}
		for _, permName := range models.DefaultPermissionNamesForRole(roleName) {
			perm, ok := permByName[models.NormalizePermissionName(permName)]
			// Izin bawaan yang barisnya terhapus sudah dijadwalkan untuk
			// dipulihkan pada transaksi yang sama, jadi tetap boleh dipakai.
			if !ok || !perm.IsActive {
				continue
			}
			grants = append(grants, grantRow{uuid.NewString(), perm.ID, role.ID})
			granted++
		}
		markSeeded = append(markSeeded, role.ID)
	}

	err := DB.Transaction(func(tx *gorm.DB) error {
		if len(inserts) > 0 {
			placeholders := make([]string, 0, len(inserts))
			args := make([]interface{}, 0, len(inserts)*6)
			for _, p := range inserts {
				placeholders = append(placeholders, "(?, ?, ?, ?, ?, ?, 1, NOW(), NOW())")
				args = append(args, p.id, p.name, p.label, p.module, p.description, p.menu)
			}
			if err := tx.Exec(`INSERT INTO permissions
				(id, name, label, module, description, menu_identifier, is_active, created_at, updated_at)
				VALUES `+strings.Join(placeholders, ", "), args...).Error; err != nil {
				return err
			}
		}
		for _, u := range updates {
			if err := tx.Unscoped().Model(&models.Permission{}).
				Where("id = ?", u.id).Updates(u.updates).Error; err != nil {
				return err
			}
		}
		if len(grants) > 0 {
			placeholders := make([]string, 0, len(grants))
			args := make([]interface{}, 0, len(grants)*3)
			for _, g := range grants {
				placeholders = append(placeholders, "(?, ?, ?, NOW(), NOW())")
				args = append(args, g.id, g.permissionID, g.roleID)
			}
			if err := tx.Exec(`INSERT INTO permission_role
				(id, permission_id, role_id, created_at, updated_at)
				VALUES `+strings.Join(placeholders, ", "), args...).Error; err != nil {
				return err
			}
		}
		if len(markSeeded) > 0 {
			if err := tx.Model(&models.Role{}).
				Where("id IN ? AND permission_seeded_at IS NULL", markSeeded).
				Update("permission_seeded_at", gorm.Expr("NOW()")).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		log.Println("[SEED] Gagal menyelaraskan izin bawaan:", err)
		return 0, 0
	}
	if created > 0 || granted > 0 {
		log.Printf("[SEED] Katalog izin: %d izin dibuat, %d grant awal diberikan", created, granted)
	}
	return created, granted
}
