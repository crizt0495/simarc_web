package models

import "testing"

func TestBuiltinPermissionsAreUniqueAndNormalized(t *testing.T) {
	defs := BuiltinPermissions()
	if len(defs) == 0 {
		t.Fatal("katalog izin bawaan tidak boleh kosong")
	}
	seen := make(map[string]bool, len(defs))
	for _, d := range defs {
		if d.Name == "" || d.Label == "" {
			t.Fatalf("izin tanpa nama/label: %+v", d)
		}
		if got := NormalizePermissionName(d.Name); got != d.Name {
			t.Errorf("nama izin %q belum ternormalisasi, menjadi %q", d.Name, got)
		}
		if seen[d.Name] {
			t.Errorf("nama izin duplikat: %q", d.Name)
		}
		seen[d.Name] = true
		if d.MenuIdentifier != "" && MenuPermissionName(d.MenuIdentifier) != d.Name {
			t.Errorf("identifier menu %q tidak cocok dengan izin %q", d.MenuIdentifier, d.Name)
		}
	}
}

func TestNormalizePermissionName(t *testing.T) {
	cases := map[string]string{
		"  Laporan / Arsip  ": "laporan.arsip",
		"menu..dashboard":     "menu.dashboard",
		"arsip create":        "arsip.create",
		"/arsip/":             "arsip",
	}
	for in, want := range cases {
		if got := NormalizePermissionName(in); got != want {
			t.Errorf("NormalizePermissionName(%q) = %q, ingin %q", in, got, want)
		}
	}
}

func TestMenuPermissionName(t *testing.T) {
	if got := MenuPermissionName("laporan/arsip"); got != "menu.laporan.arsip" {
		t.Errorf("MenuPermissionName = %q", got)
	}
	if got := MenuPermissionName(""); got != "menu.dashboard" {
		t.Errorf("MenuPermissionName kosong = %q", got)
	}
}

func TestDefaultPermissionNamesForRole(t *testing.T) {
	admin := map[string]bool{}
	for _, name := range DefaultPermissionNamesForRole("Admin") {
		admin[name] = true
	}
	for _, d := range BuiltinPermissions() {
		if !admin[d.Name] {
			t.Errorf("Admin seharusnya mendapat izin %q", d.Name)
		}
	}

	viewer := map[string]bool{}
	for _, name := range DefaultPermissionNamesForRole("Viewer") {
		viewer[name] = true
	}
	if viewer["menu.roles"] || viewer["role.manage"] || viewer["arsip.delete"] {
		t.Error("Viewer tidak boleh mendapat izin administrasi atau tulis")
	}

	petugas := map[string]bool{}
	for _, name := range DefaultPermissionNamesForRole("Petugas") {
		petugas[name] = true
	}
	for _, required := range []string{"menu.arsip", "arsip.create", "arsip.update", "retensi.manage"} {
		if !petugas[required] {
			t.Errorf("Petugas seharusnya mendapat izin %q", required)
		}
	}
	if petugas["role.manage"] || petugas["settings.manage"] {
		t.Error("Petugas tidak boleh mendapat izin administrasi")
	}
}

func TestIsBuiltinPermissionName(t *testing.T) {
	for _, name := range []string{"menu.dashboard", "arsip.create", "role.manage"} {
		if !IsBuiltinPermissionName(name) {
			t.Errorf("%q seharusnya dikenal sebagai izin bawaan", name)
		}
	}
	if IsBuiltinPermissionName("laporan.khusus") {
		t.Error("izin buatan tidak boleh dianggap bawaan")
	}
}
