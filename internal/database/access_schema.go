package database

import (
	"log"

	"arsippro/internal/models"
)

// EnsureAccessControlSchema melakukan perbaikan skema ringan yang diperlukan
// fitur role/permission tanpa menaikkan SchemaVersion. Kenaikan versi memicu
// AutoMigrate penuh dan pernah gagal pada foreign key lama; pemeriksaan ini
// hanya menyentuh tabel hak akses dan aman dijalankan tiap startup.
//
// Seluruh metadata dibaca dalam SATU query information_schema. Sebelumnya
// fungsi ini menembak ~25 query berurutan (tableExists/columnExists per
// kolom), yang di TiDB Cloud berarti puluhan round-trip dan menjadi penyebab
// utama layar "memuat data" terasa lambat setiap aplikasi dibuka.
func EnsureAccessControlSchema() error {
	if DB == nil || IsSQLite() {
		return nil
	}

	requiredTables := []string{"roles", "users", "permissions", "permission_role"}

	type columnRow struct {
		TableName  string `gorm:"column:table_name"`
		ColumnName string `gorm:"column:column_name"`
	}
	var cols []columnRow
	if err := DB.Raw(`SELECT table_name, column_name
		FROM information_schema.columns
		WHERE table_schema = DATABASE()
			AND table_name IN ('roles','users','permissions','permission_role')`).Scan(&cols).Error; err != nil {
		return err
	}

	// Tabel yang belum lengkap (instalasi baru) dilewati; AutoMigrate yang
	// akan membuatnya, lalu startup berikutnya melengkapi kolom.
	tables := make(map[string]bool, len(requiredTables))
	existing := make(map[string]bool, len(cols))
	for _, c := range cols {
		tables[c.TableName] = true
		existing[c.TableName+"."+c.ColumnName] = true
	}
	for _, t := range requiredTables {
		if !tables[t] {
			return nil
		}
	}

	addColumns(existing, "roles", []columnDef{
		{"nama_role", "VARCHAR(100) NULL"},
		{"keterangan", "TEXT NULL"},
		{"deleted_at", "DATETIME(3) NULL"},
		{"permission_seeded_at", "DATETIME(3) NULL"},
	})
	addColumns(existing, "users", []columnDef{
		{"is_active", "TINYINT(1) NOT NULL DEFAULT 1"},
		{"failed_attempts", "INT NOT NULL DEFAULT 0"},
		{"locked_until", "DATETIME(3) NULL"},
		{"last_login_at", "DATETIME(3) NULL"},
	})
	addColumns(existing, "permissions", []columnDef{
		{"label", "VARCHAR(255) NOT NULL DEFAULT ''"},
		{"description", "VARCHAR(255) NULL"},
		{"menu_identifier", "VARCHAR(255) NULL"},
		{"is_active", "TINYINT(1) NOT NULL DEFAULT 1"},
		{"deleted_at", "DATETIME(3) NULL"},
	})
	addColumns(existing, "permission_role", []columnDef{
		{"created_at", "DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)"},
		{"updated_at", "DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)"},
	})

	// Bentuk kanonik pivot memakai id UUID sebagai PRIMARY KEY. Perbaikan
	// berat hanya dijalankan bila skema lama masih terdeteksi.
	if !existing["permission_role.id"] || !permissionRolePrimaryIsID() {
		ensurePermissionRoleIdColumn()
	}
	ensurePermissionRolePairIndex()
	return nil
}

type columnDef struct {
	name string
	ddl  string
}

func addColumns(existing map[string]bool, table string, cols []columnDef) {
	for _, c := range cols {
		if existing[table+"."+c.name] {
			continue
		}
		q := "ALTER TABLE " + table + " ADD COLUMN " + c.name + " " + c.ddl
		if err := DB.Exec(q).Error; err != nil {
			log.Printf("[AKSES] Gagal menambah kolom %s.%s: %v", table, c.name, err)
		} else {
			log.Printf("[AKSES] Menambah kolom %s.%s", table, c.name)
		}
	}
}

func permissionRolePrimaryIsID() bool {
	var col string
	err := DB.Raw(`SELECT column_name FROM information_schema.key_column_usage
		WHERE table_schema = DATABASE() AND table_name = 'permission_role'
			AND constraint_name = 'PRIMARY'
		ORDER BY ordinal_position LIMIT 1`).Scan(&col).Error
	return err == nil && col == "id"
}

// ensurePermissionRolePairIndex menjaga satu grant per pasangan role+izin.
// Duplikat lama dibuang (id UUID terkecil yang dipertahankan) sebelum unique
// index dipasang supaya ALTER tidak gagal pada database yang sudah dipakai.
func ensurePermissionRolePairIndex() {
	var n int64
	if err := DB.Raw(`SELECT COUNT(1) FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = 'permission_role'
			AND index_name = 'uniq_permission_role_pair'`).Scan(&n).Error; err != nil {
		return
	}
	if n > 0 {
		return
	}

	var rows []models.PermissionRole
	if err := DB.Order("id asc").Find(&rows).Error; err != nil {
		log.Println("[AKSES] Gagal membaca data permission_role:", err)
		return
	}
	seen := make(map[[2]string]bool, len(rows))
	dups := make([]string, 0)
	for _, r := range rows {
		key := [2]string{r.RoleID, r.PermissionID}
		if seen[key] {
			dups = append(dups, r.ID)
			continue
		}
		seen[key] = true
	}
	if len(dups) > 0 {
		if err := DB.Where("id IN ?", dups).Delete(&models.PermissionRole{}).Error; err != nil {
			log.Printf("[AKSES] Gagal membuang %d grant duplikat: %v", len(dups), err)
			return
		}
		log.Printf("[AKSES] Membuang %d grant duplikat", len(dups))
	}
	if err := DB.Exec(`ALTER TABLE permission_role
		ADD UNIQUE INDEX uniq_permission_role_pair (permission_id, role_id)`).Error; err != nil {
		log.Println("[AKSES] Gagal menambah indeks unik permission_role:", err)
		return
	}
	log.Println("[AKSES] Indeks unik permission_role siap")
}
