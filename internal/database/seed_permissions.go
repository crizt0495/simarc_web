package database

import (
	"log"
	"time"

	"arsippro/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SeedPermissions menyelaraskan katalog izin bawaan dan memberikan hak awal
// pada role bawaan yang belum memiliki izin sama sekali. Aman diulang: izin
// yang sudah ada tidak ditimpa (label/status buatan admin dipertahankan), dan
// grant hanya dibuat untuk role dengan 0 izin.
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
		Label          string     `gorm:"column:label"`
		Module         string     `gorm:"column:module"`
		Description    string     `gorm:"column:description"`
		MenuIdentifier string     `gorm:"column:menu_identifier"`
		DeletedAt      *time.Time `gorm:"column:deleted_at"`
	}
	type roleSeedRow struct {
		ID                 string     `gorm:"column:id"`
		PermissionSeededAt *time.Time `gorm:"column:permission_seeded_at"`
	}

	err := DB.Transaction(func(tx *gorm.DB) error {
		for _, def := range models.BuiltinPermissions() {
			name := models.NormalizePermissionName(def.Name)
			// Raw + Scan menghindari log "record not found" dari GORM pada
			// setiap izin baru saat startup pertama.
			var found []permSeedRow
			if err := tx.Raw(`SELECT id, label, module, description, menu_identifier, deleted_at
				FROM permissions WHERE name = ? LIMIT 1`, name).Scan(&found).Error; err != nil {
				return err
			}
			if len(found) == 0 {
				id := uuid.NewString()
				if err := tx.Exec(`INSERT INTO permissions
					(id, name, label, module, description, menu_identifier, is_active, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, 1, NOW(), NOW())`,
					id, name, def.Label, def.Module, def.Description, def.MenuIdentifier).Error; err != nil {
					return err
				}
				created++
				continue
			}
			existing := found[0]

			// Hanya lengkapi kolom yang kosong dan pulihkan baris yang dihapus.
			// Label, modul, keterangan, dan status yang sudah diatur admin
			// tidak boleh berubah setiap aplikasi dibuka.
			updates := map[string]interface{}{}
			if existing.DeletedAt != nil {
				updates["deleted_at"] = nil
			}
			if existing.Label == "" {
				updates["label"] = def.Label
			}
			if existing.Module == "" {
				updates["module"] = def.Module
			}
			if existing.Description == "" {
				updates["description"] = def.Description
			}
			if existing.MenuIdentifier == "" {
				updates["menu_identifier"] = def.MenuIdentifier
			}
			if len(updates) > 0 {
				if err := tx.Unscoped().Model(&models.Permission{}).
					Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
					return err
				}
			}
		}

		for _, roleName := range models.BuiltinRoleNames() {
			var foundRoles []roleSeedRow
			if err := tx.Raw(`SELECT id, permission_seeded_at FROM roles
				WHERE name = ? AND deleted_at IS NULL LIMIT 1`, roleName).Scan(&foundRoles).Error; err != nil {
				return err
			}
			if len(foundRoles) == 0 {
				continue
			}
			role := foundRoles[0]
			var n int64
			if err := tx.Table("permission_role").Where("role_id = ?", role.ID).Count(&n).Error; err != nil {
				return err
			}
			markSeeded := func() error {
				if role.PermissionSeededAt != nil {
					return nil
				}
				return tx.Model(&models.Role{}).Where("id = ?", role.ID).
					Update("permission_seeded_at", gorm.Expr("NOW()")).Error
			}
			if n > 0 {
				if err := markSeeded(); err != nil {
					return err
				}
				continue
			}
			// Role yang memang sengaja dikosongkan admin tidak boleh diberi
			// hak awal lagi saat aplikasi dibuka ulang.
			if role.PermissionSeededAt != nil {
				continue
			}
			for _, permName := range models.DefaultPermissionNamesForRole(roleName) {
				var permID string
				if err := tx.Raw(`SELECT id FROM permissions
					WHERE name = ? AND is_active = 1 AND deleted_at IS NULL LIMIT 1`, permName).Scan(&permID).Error; err != nil {
					return err
				}
				if permID == "" {
					continue
				}
				row := models.PermissionRole{
					ID:           uuid.NewString(),
					PermissionID: permID,
					RoleID:       role.ID,
				}
				if err := tx.Create(&row).Error; err != nil {
					log.Printf("[SEED] Gagal memberi izin %s ke role %s: %v", permName, roleName, err)
					continue
				}
				granted++
			}
			if err := markSeeded(); err != nil {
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
