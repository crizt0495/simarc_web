/**
 * devmock — dipakai HANYA saat frontend dibuka di browser biasa
 * (vite dev/preview) tanpa embedding Wails, agar shell & semua halaman
 * bisa diuji visual dengan data contoh. Di dalam aplikasi Wails asli,
 * `window.go` selalu di-inject runtime → shim ini tak pernah aktif.
 */
import type { } from './bindings';

export function installDevMock(): boolean {
  if (typeof window === 'undefined' || (window as any).go) return false;
  const stats = {
    total: 4194, total_items: 11217, aktif: 3129, inaktif: 904,
    siap_penyusutan: 35, musnah: 12, with_file: 1626, without_file: 2568,
    spj: 1143, non_spj: 2987, unclassified: 41, pemberkasan: 128,
  };
  const extras = {
    recentActivities: [
      { userName: 'Administrator', description: 'Menambahkan arsip baru "SK Tim Pembina KORPS Musik Manggala Praja Pemerintahan Kota Probolinggo Sandbox"', action: 'create', createdAt: '06 Feb 2026 09:12' },
      { userName: 'Arsiparis', description: 'Memperbarui lokasi penyimpanan box RC ke A-01-02', action: 'update', createdAt: '06 Feb 2026 08:54' },
      { userName: 'Administrator', description: 'Backup database berhasil dijalankan', action: 'backup', createdAt: '06 Feb 2026 08:30' },
      { userName: 'Arsiparis', description: 'Klasifikasi ulang arsip SPJ tahun 2020', action: 'update', createdAt: '05 Feb 2026 16:41' },
      { userName: 'Administrator', description: 'Membuat berkas pemberkasan baru 2026', action: 'create', createdAt: '05 Feb 2026 15:02' },
    ],
    digitalFile: { with: 1626, without: 2568, percent: 38.77 },
    boxStats: {
      totalRcBoxes: 48, boxMurniSpj: 18, boxMurniNonSpj: 22, boxCampuran: 8,
      rcDigitalPercent: 34, listAll: [], listMurniSpj: [], listMurniNonSpj: [], listCampuran: [],
    },
    forecast: Array.from({ length: 6 }, (_, i) => {
      const d = new Date();
      d.setMonth(d.getMonth() + i + 1);
      return { month: d.toLocaleDateString('id-ID', { month: 'short', year: '2-digit' }), predictedCount: 3600 + i * 140 };
    }),
    observed: [1.0, 2.0, 3.0, 4.0, 5.0, 6.0],
  };
  const permissions = [
    { id: 'p-1', name: 'menu.dashboard', label: 'Dashboard Utama', module: 'Dashboard', description: 'Membuka menu Dashboard Utama', menuIdentifier: 'dashboard', isActive: true, builtin: true, roleCount: 4 },
    { id: 'p-2', name: 'menu.arsip', label: 'Daftar Arsip', module: 'Manajemen Arsip', description: 'Membuka menu Daftar Arsip', menuIdentifier: 'arsip', isActive: true, builtin: true, roleCount: 4 },
    { id: 'p-3', name: 'arsip.create', label: 'Tambah Arsip', module: 'Manajemen Arsip', description: 'Membuat arsip baru', menuIdentifier: '', isActive: true, builtin: true, roleCount: 3 },
    { id: 'p-4', name: 'arsip.update', label: 'Ubah Arsip', module: 'Manajemen Arsip', description: 'Mengubah data arsip', menuIdentifier: '', isActive: true, builtin: true, roleCount: 3 },
    { id: 'p-5', name: 'arsip.delete', label: 'Hapus Arsip', module: 'Manajemen Arsip', description: 'Menghapus arsip', menuIdentifier: '', isActive: true, builtin: true, roleCount: 2 },
    { id: 'p-6', name: 'menu.roles', label: 'Manajemen Role', module: 'Administrasi', description: 'Membuka menu Manajemen Role', menuIdentifier: 'roles', isActive: true, builtin: true, roleCount: 1 },
    { id: 'p-7', name: 'role.manage', label: 'Kelola Role', module: 'Administrasi', description: 'Membuat, mengubah, dan menghapus role', menuIdentifier: '', isActive: true, builtin: true, roleCount: 1 },
  ];
  const roles = [
    { id: 'r-1', name: 'Admin', namaRole: 'Administrator', keterangan: 'Akses penuh', permissionCount: permissions.length, isBuiltin: true, created: '2026-01-01 08:00:00', updated: '2026-01-01 08:00:00' },
    { id: 'r-2', name: 'Petugas', namaRole: 'Petugas', keterangan: 'Petugas pengarsipan', permissionCount: 5, isBuiltin: true, created: '2026-01-01 08:00:00', updated: '2026-01-01 08:00:00' },
    { id: 'r-3', name: 'Staf Khusus', namaRole: 'Staf Khusus', keterangan: 'Role contoh', permissionCount: 2, isBuiltin: false, created: '2026-02-01 10:00:00', updated: '2026-02-01 10:00:00' },
  ];
  const arsip = Array.from({ length: 6 }, (_, i) => ({
    id: `a${i}`,
    nomor: `KO39/0${11153210 + i}`,
    nama: 'SK Tim Pembina KORPS Musik Manggala Praja Pemerintah Kota Probolinggo' + (i ? ' ' + (i + 1) : ''),
    uraian: 'Surat No.188.45/137/425.012/2020 dari Walikota Probolinggo tentang pembinaan korps musik kota.',
    status: i % 3 === 0 ? 'aktif' : i % 3 === 1 ? 'inaktif' : 'diberkaskan',
    unit: 'Bagian Pemerintahan',
    unitId: 'unit-1',
    lokasiArsipId: 'lok-1',
    kategori: 'Kawalan Digital SPJ',
    tanggal: `2026-0${(i % 8) + 1}-1${i % 9}`,
    jumlah: i + 2,
    satuan: 'Berkas',
    nilai: i % 2 ? 12500000.5 : null,
    nomor_spm: '',
    berkas: i % 2 === 0,
    created: '2026-02-01 09:00:00',
    updated: '2026-02-05 10:00:00',
  }));
  const opts = {
    unitKerja: [{ id: 'unit-1', name: 'Bagian Pemerintahan' }],
    kodeKlasifikasi: [{ id: 'kl-1', name: 'KEU - Keuangan' }],
    lokasiArsip: [{ id: 'lok-1', name: 'Ruang Record Center Lt. 1' }],
    jenisArsip: [{ id: 'jns-1', name: 'Kawalan Digital SPJ' }],
    pemberkasan: [{ id: 'pem-1', name: 'Berkas 2026' }],
  };
  (window as any).go = {
    main: {
      App: {
        GetStatus: async () => ({ app: 'SIMARC', db_ok: true, os: 'linux', arch: 'amd64' }),
        GetProfile: async () => ({
          id: 'u-1', name: 'Administrator', role: 'Admin', roleId: 'r-1',
          isLoggedIn: true, isAdmin: true,
        }),
        GetMyPermissions: async () => ({
          isAdmin: true, all: true,
          permissions: permissions.map((p) => p.name),
          menus: [],
        }),
        CanDo: async () => true,
        Login: async (username: string) => ({
          id: 'u-1', name: 'Administrator', role: 'Admin', roleId: 'r-1',
          isLoggedIn: true, isAdmin: true, username,
        }),
        Logout: async () => undefined,
        PingBackend: async () => 'pong @ 00:00:00',
        QuitApp: async () => { document.title = 'quit'; },
        ListArsip: async () => arsip,
        ListArsipDetail: async () => arsip,
        CreateArsipFull: async (input: any) => ({ id: 'new-' + Date.now(), nomor: input?.nomor || 'AUTO-0001' }),
        UpdateArsip: async () => ({}),
        DeleteArsip: async () => undefined,
        UploadArsipDigitalData: async () => ({}),
        GetDashboardStats: async () => stats,
        GetDashboardExtras: async () => extras,
        GetMasterOptions: async () => opts,
        RefreshMasterOptions: async () => opts,
        GetSettings: async () => ({
          appName: 'SIMARC', window: 'maximized',
          digitalStorage: 'auto', digitalCloudReady: false, digitalS3Configured: false,
          digitalRcloneRemote: '', digitalRclonePath: 'simarc-digital', digitalRcloneReady: false,
          digitalBackend: 'lokal',
          offsiteEnabled: false, offsiteHour: 2, offsiteMinute: 0,
          offsiteS3Endpoint: '', offsiteS3Region: 'auto', offsiteS3Bucket: '',
          offsiteS3AccessKey: '', offsiteS3Prefix: 'simarc', envFile: '~/.env',
        }),
        GetSyncStatus: async () => ({ enabled: false, ready: false, nodeId: '', intervalMinutes: 5, pendingChanges: 0 }),
        SaveSettings: async () => ({ saved: 1 }),
        RunSyncNow: async () => ({ pushed: 0, pulled: 0 }),
        ListRoles: async () => roles,
        SaveRole: async (input: any) => ({ id: input?.id || 'r-new' }),
        DeleteRole: async () => undefined,
        ListPermissions: async () => permissions,
        GetRolePermissions: async (roleId: string) => ({
          roleId,
          roleName: roles.find((r) => r.id === roleId)?.name ?? 'Role',
          permissionIds: roleId === 'r-3' ? ['p-1', 'p-2'] : permissions.map((p) => p.id),
          permissions: roleId === 'r-3' ? permissions.slice(0, 2) : permissions,
        }),
        SaveRolePermissions: async (_roleId: string, ids: string[]) => ({ roleId: _roleId, count: ids.length }),
        RefreshPermissions: async () => ({ created: 0, granted: 0 }),
        ReconnectDb: async () => ({ ok: true }),
      },
    },
  };
  return true;
}
