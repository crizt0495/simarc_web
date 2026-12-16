package main

import (
	"fmt"
	"sort"
	"strings"

	"arsippro/internal/database"
	"arsippro/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// accessContext merangkum hak efektif pengguna yang sedang login. Admin selalu
// mendapat semua izin; pengguna lain hanya mendapat grant aktif dari rolenya.
type accessContext struct {
	IsAdmin     bool
	All         bool
	Permissions map[string]bool
	Menu        map[string]bool
}

func (a *App) currentAccess() accessContext {
	ctx := accessContext{Permissions: map[string]bool{}, Menu: map[string]bool{}}
	if database.DB == nil || a.currentUserID == "" {
		return ctx
	}

	var user models.User
	if err := database.DB.Preload("Role").First(&user, "id = ?", a.currentUserID).Error; err != nil {
		return ctx
	}
	if !user.IsActive || user.Role == nil || user.Role.Name == "" {
		return ctx
	}
	if user.IsAdmin() {
		ctx.IsAdmin = true
		ctx.All = true
		for _, def := range models.BuiltinPermissions() {
			ctx.Permissions[def.Name] = true
			if def.MenuIdentifier != "" {
				ctx.Menu[def.MenuIdentifier] = true
			}
		}
		return ctx
	}

	type grant struct {
		Name string `gorm:"column:name"`
		Menu string `gorm:"column:menu_identifier"`
	}
	var rows []grant
	if err := database.DB.Table("permission_role pr").
		Select("p.name AS name, p.menu_identifier AS menu_identifier").
		Joins("JOIN permissions p ON p.id = pr.permission_id").
		Joins("JOIN roles r ON r.id = pr.role_id").
		Where(`pr.role_id = ? AND p.is_active = 1 AND p.deleted_at IS NULL
			AND r.deleted_at IS NULL`, user.RoleID).
		Scan(&rows).Error; err != nil {
		return ctx
	}
	for _, row := range rows {
		ctx.Permissions[row.Name] = true
		if row.Menu != "" {
			ctx.Menu[row.Menu] = true
		}
	}
	return ctx
}

func isBuiltinRoleName(name string) bool {
	for _, builtin := range models.BuiltinRoleNames() {
		if strings.EqualFold(strings.TrimSpace(name), builtin) {
			return true
		}
	}
	return false
}

func permissionLabel(name string) string {
	for _, def := range models.BuiltinPermissions() {
		if def.Name == name {
			return def.Label
		}
	}
	return name
}

func permissionAllowed(ctx accessContext, name string) bool {
	return ctx.IsAdmin || ctx.All || ctx.Permissions[name] || ctx.Permissions["*"]
}

// requirePermission dipakai backend sebelum operasi yang mengubah data.
// Frontend menyembunyikan menu, backend tetap menjadi garis pertahanan utama.
func (a *App) requirePermission(name string) error {
	if permissionAllowed(a.currentAccess(), name) {
		return nil
	}
	return fmt.Errorf("akses ditolak: izin \"%s\" belum diberikan kepada role Anda", permissionLabel(name))
}

// CanDo diekspos ke frontend untuk menyembunyikan tombol aksi tertentu.
func (a *App) CanDo(name string) bool {
	return permissionAllowed(a.currentAccess(), name)
}

// GetMyPermissions mengembalikan kumpulan izin efektif sesi saat ini.
func (a *App) GetMyPermissions() map[string]interface{} {
	// Cache per-user: endpoint ini dipanggil saat bootstrap dan berguna
	// untuk menghindari query hak akses berulang (terutama versi web yang
	// membuat App baru per request).
	if a.currentUserID != "" {
		if cached, ok := a.getPermCache(a.currentUserID); ok {
			return cached
		}
	}
	ctx := a.currentAccess()
	names := make([]string, 0, len(ctx.Permissions))
	for name := range ctx.Permissions {
		names = append(names, name)
	}
	sort.Strings(names)
	menus := make([]string, 0, len(ctx.Menu))
	for menu := range ctx.Menu {
		menus = append(menus, menu)
	}
	sort.Strings(menus)
	out := map[string]interface{}{
		"isAdmin":     ctx.IsAdmin,
		"all":         ctx.All,
		"permissions": names,
		"menus":       menus,
	}
	if a.currentUserID != "" {
		a.setPermCache(a.currentUserID, out)
	}
	return out
}

// syncSessionUser menyegarkan profil sesi bila data pengguna sendiri diubah.
func (a *App) syncSessionUser(id string) {
	if database.DB == nil || id == "" || id != a.currentUserID {
		return
	}
	var u models.User
	if err := database.DB.Preload("Role").First(&u, "id = ?", id).Error; err != nil {
		a.Logout()
		return
	}
	role := "Pengguna"
	if u.Role != nil && u.Role.Name != "" {
		role = u.Role.Name
	}
	a.currentProfile = map[string]interface{}{
		"id": u.ID, "name": u.Name, "role": role, "roleId": u.RoleID,
		"isLoggedIn": true, "isAdmin": u.IsAdmin(),
	}
}

type permissionRow struct {
	ID             string `gorm:"column:id"`
	Name           string `gorm:"column:name"`
	Label          string `gorm:"column:label"`
	Module         string `gorm:"column:module"`
	Description    string `gorm:"column:description"`
	MenuIdentifier string `gorm:"column:menu_identifier"`
	IsActive       bool   `gorm:"column:is_active"`
	RoleCount      int64  `gorm:"column:role_count"`
	Builtin        bool   `gorm:"-"`
}

func (p permissionRow) toMap() map[string]interface{} {
	return map[string]interface{}{
		"id": p.ID, "name": p.Name, "label": p.Label, "module": p.Module,
		"description": p.Description, "menuIdentifier": p.MenuIdentifier,
		"isActive": p.IsActive, "roleCount": p.RoleCount, "builtin": p.Builtin,
	}
}

// ListPermissions mengembalikan katalog izin beserta jumlah role yang
// menggunakannya.
func (a *App) ListPermissions() ([]map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if !a.CanDo("menu.permissions") && !a.CanDo("role.manage") && !a.CanDo("permission.manage") {
		return nil, fmt.Errorf("akses ditolak: tidak memiliki izin melihat katalog izin")
	}
	var rows []permissionRow
	err := database.DB.Table("permissions p").
		Select(`p.id, p.name, p.label, p.module, p.description, p.menu_identifier, p.is_active,
			(SELECT COUNT(*) FROM permission_role pr
				JOIN roles r ON r.id = pr.role_id AND r.deleted_at IS NULL
				WHERE pr.permission_id = p.id) AS role_count`).
		Where("p.deleted_at IS NULL").
		Order("p.module asc, p.name asc").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		row.Builtin = models.IsBuiltinPermissionName(row.Name)
		out = append(out, row.toMap())
	}
	return out, nil
}

// SavePermissions membuat atau mengubah satu izin katalog.
func (a *App) SavePermission(in map[string]interface{}) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("permission.manage"); err != nil {
		return nil, err
	}
	name := models.NormalizePermissionName(mStr(in, "name"))
	if name == "" {
		return nil, fmt.Errorf("nama izin wajib diisi")
	}
	id := strings.TrimSpace(mStr(in, "id"))

	var existing permissionRow
	err := database.DB.Unscoped().Table("permissions").Where("name = ?", name).First(&existing).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return nil, err
	}
	if err == nil && id == "" && existing.ID != "" {
		return nil, fmt.Errorf("nama izin \"%s\" sudah digunakan", name)
	}
	if id == "" {
		p := models.Permission{
			ID:             uuid.NewString(),
			Name:           name,
			Label:          strings.TrimSpace(mStr(in, "label")),
			Module:         strings.TrimSpace(mStr(in, "module")),
			Description:    strings.TrimSpace(mStr(in, "description")),
			MenuIdentifier: models.NormalizePermissionName(mStr(in, "menuIdentifier")),
			IsActive:       true,
		}
		if p.Label == "" {
			p.Label = name
		}
		if p.Module == "" {
			p.Module = "Lainnya"
		}
		if p.MenuIdentifier != "" {
			p.MenuIdentifier = strings.ReplaceAll(p.MenuIdentifier, ".", "/")
		}
		if hasKey(in, "isActive") {
			p.IsActive = mBool(in, "isActive")
		}
		if err := database.DB.Create(&p).Error; err != nil {
			return nil, err
		}
		a.invalidateMasterCache()
		a.writeActivity("tambah_izin", "Menambah izin "+name, "permissions", p.ID)
		return map[string]interface{}{"id": p.ID}, nil
	}

	var current models.Permission
	if err := database.DB.Unscoped().First(&current, "id = ?", id).Error; err != nil {
		return nil, fmt.Errorf("izin tidak ditemukan")
	}
	var otherID string
	if err := database.DB.Unscoped().Table("permissions").
		Where("name = ? AND id <> ?", name, id).Limit(1).Scan(&otherID).Error; err != nil {
		return nil, err
	}
	if otherID != "" {
		return nil, fmt.Errorf("nama izin \"%s\" sudah digunakan", name)
	}
	if models.IsBuiltinPermissionName(current.Name) && current.Name != name {
		return nil, fmt.Errorf("nama izin bawaan tidak boleh diganti")
	}
	updates := map[string]interface{}{
		"name":            name,
		"label":           strings.TrimSpace(mStr(in, "label")),
		"module":          strings.TrimSpace(mStr(in, "module")),
		"description":     strings.TrimSpace(mStr(in, "description")),
		"menu_identifier": strings.ReplaceAll(models.NormalizePermissionName(mStr(in, "menuIdentifier")), ".", "/"),
		"deleted_at":      nil,
	}
	if hasKey(in, "isActive") {
		updates["is_active"] = mBool(in, "isActive")
	}
	if err := database.DB.Unscoped().Model(&models.Permission{}).
		Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	a.invalidateMasterCache()
	a.writeActivity("ubah_izin", "Mengubah izin "+name, "permissions", id)
	return map[string]interface{}{"id": id}, nil
}

// DeletePermissions menghapus izin buatan dan seluruh grant yang terkait.
func (a *App) DeletePermission(id string) error {
	if database.DB == nil {
		return fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("permission.manage"); err != nil {
		return err
	}
	var p models.Permission
	if err := database.DB.First(&p, "id = ?", id).Error; err != nil {
		return fmt.Errorf("izin tidak ditemukan")
	}
	if models.IsBuiltinPermissionName(p.Name) {
		return fmt.Errorf("izin bawaan tidak boleh dihapus — cukup nonaktifkan")
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("permission_id = ?", id).Delete(&models.PermissionRole{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Permission{}, "id = ?", id).Error
	})
	if err != nil {
		return err
	}
	a.invalidateMasterCache()
	a.writeActivity("hapus_izin", "Menghapus izin "+p.Name, "permissions", id)
	return nil
}

// RefreshPermissions memulihkan izin bawaan yang belum ada tanpa menimpa
// pelabelan atau penonaktifan yang sudah diatur pengguna.
func (a *App) RefreshPermissions() (map[string]interface{}, error) {
	if err := a.requirePermission("permission.manage"); err != nil {
		return nil, err
	}
	created, granted := database.SeedPermissions()
	a.invalidateMasterCache()
	a.writeActivity("sync_izin", "Menyelaraskan katalog izin bawaan", "permissions", "")
	return map[string]interface{}{"created": created, "granted": granted}, nil
}

// GetRolePermissions mengembalikan seluruh izin yang saat ini melekat pada role.
func (a *App) GetRolePermissions(roleID string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("role.manage"); err != nil {
		return nil, err
	}
	var role models.Role
	if err := database.DB.First(&role, "id = ?", roleID).Error; err != nil {
		return nil, fmt.Errorf("role tidak ditemukan")
	}
	var rows []permissionRow
	err := database.DB.Table("permissions p").
		Select(`p.id, p.name, p.label, p.module, p.description, p.menu_identifier, p.is_active, 1 AS role_count`).
		Joins("JOIN permission_role pr ON pr.permission_id = p.id").
		Where("pr.role_id = ? AND p.deleted_at IS NULL", roleID).
		Order("p.module asc, p.name asc").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	items := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		row.Builtin = models.IsBuiltinPermissionName(row.Name)
		ids = append(ids, row.ID)
		items = append(items, row.toMap())
	}
	return map[string]interface{}{
		"roleId": roleID, "roleName": role.Name,
		"permissionIds": ids, "permissions": items,
	}, nil
}

// SaveRolePermissions mengganti seluruh izin sebuah role secara atomik.
func (a *App) SaveRolePermissions(roleID string, permissionIDs []string) (map[string]interface{}, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("database belum siap")
	}
	if err := a.requirePermission("role.manage"); err != nil {
		return nil, err
	}
	var role models.Role
	if err := database.DB.First(&role, "id = ?", roleID).Error; err != nil {
		return nil, fmt.Errorf("role tidak ditemukan")
	}

	uniq := make([]string, 0, len(permissionIDs))
	seen := make(map[string]bool, len(permissionIDs))
	for _, id := range permissionIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	valid := int64(0)
	if len(uniq) > 0 {
		if err := database.DB.Model(&models.Permission{}).
			Where("id IN ? AND is_active = 1 AND deleted_at IS NULL", uniq).
			Count(&valid).Error; err != nil {
			return nil, err
		}
	}
	if valid != int64(len(uniq)) {
		return nil, fmt.Errorf("sebagian izin tidak ditemukan atau tidak aktif")
	}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("role_id = ?", roleID).Delete(&models.PermissionRole{}).Error; err != nil {
			return err
		}
		for _, permissionID := range uniq {
			row := models.PermissionRole{
				ID:           uuid.NewString(),
				PermissionID: permissionID,
				RoleID:       roleID,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		// Tandai role sudah memiliki konfigurasi hak (boleh kosong) agar seed
		// bawaan tidak mengembalikan izin default pada startup berikutnya.
		return tx.Model(&models.Role{}).Where("id = ?", roleID).
			Update("permission_seeded_at", gorm.Expr("NOW()")).Error
	})
	if err != nil {
		return nil, err
	}
	a.invalidateMasterCache()
	a.writeActivity("hak_role", fmt.Sprintf("Memperbarui %d izin untuk role %s", len(uniq), role.Name), "roles", roleID)
	return map[string]interface{}{"roleId": roleID, "count": len(uniq)}, nil
}
