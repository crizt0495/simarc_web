package main

import "testing"

func TestPermissionAllowed(t *testing.T) {
	cases := []struct {
		name string
		ctx  accessContext
		perm string
		want bool
	}{
		{
			name: "tanpa sesi",
			ctx:  accessContext{Permissions: map[string]bool{}},
			perm: "arsip.create",
			want: false,
		},
		{
			name: "izin langsung",
			ctx:  accessContext{Permissions: map[string]bool{"arsip.create": true}},
			perm: "arsip.create",
			want: true,
		},
		{
			name: "admin",
			ctx:  accessContext{IsAdmin: true, All: true, Permissions: map[string]bool{}},
			perm: "role.manage",
			want: true,
		},
		{
			name: "wildcard",
			ctx:  accessContext{Permissions: map[string]bool{"*": true}},
			perm: "backup.manage",
			want: true,
		},
		{
			name: "izin lain",
			ctx:  accessContext{Permissions: map[string]bool{"arsip.create": true}},
			perm: "arsip.delete",
			want: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := permissionAllowed(c.ctx, c.perm); got != c.want {
				t.Fatalf("permissionAllowed() = %v, ingin %v", got, c.want)
			}
		})
	}
}

func TestIsBuiltinRoleName(t *testing.T) {
	for _, name := range []string{"Admin", "Petugas", "arsiparis", " Viewer "} {
		if !isBuiltinRoleName(name) {
			t.Errorf("%q seharusnya dikenal sebagai role bawaan", name)
		}
	}
	for _, name := range []string{"Staf Khusus", "", "admin-khusus"} {
		if isBuiltinRoleName(name) {
			t.Errorf("%q tidak boleh dianggap role bawaan", name)
		}
	}
}

func TestPermissionLabelFallsBackToKey(t *testing.T) {
	if got := permissionLabel("menu.dashboard"); got != "Dashboard Utama" {
		t.Errorf("permissionLabel = %q", got)
	}
	if got := permissionLabel("izin.khusus"); got != "izin.khusus" {
		t.Errorf("fallback permissionLabel = %q", got)
	}
}

func TestRequirePermissionWithoutSession(t *testing.T) {
	a := &App{}
	if err := a.requirePermission("role.manage"); err == nil {
		t.Fatal("permintaan tanpa sesi seharusnya ditolak")
	}
}
