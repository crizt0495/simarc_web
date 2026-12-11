/**
 * Seluruh komunikasi frontend → backend Golang berjalan lewat modul ini.
 *
 * - Aplikasi desktop (Wails): memanggil `window.go.main.App` yang di-inject
 *   runtime Wails.
 * - Versi website (Vercel): memanggil API HTTP `/api/rpc` dengan cookie sesi
 *   HttpOnly yang dipasang server.
 *
 * Frontend TIDAK PUNYA akses database secara langsung.
 */

export type Status = {
  app: string; db_ok: boolean; os: string; arch: string;
  /** Pesan galat koneksi database terakhir (kosong bila normal). */
  db_error?: string;
};

export type Profile = {
  id?: string;
  name: string;
  role: string;
  roleId?: string;
  isLoggedIn?: boolean;
  isAdmin?: boolean;
};

export type AccessContext = {
  isAdmin: boolean;
  all: boolean;
  permissions: string[];
  menus: string[];
};

/** True bila frontend berjalan di dalam aplikasi desktop (Wails). */
export const isDesktopApp = (): boolean =>
  typeof window !== 'undefined' && !!(window as any)?.go?.main?.App;

async function rpc<T>(name: string, args: any[]): Promise<T> {
  const res = await fetch('/api/rpc', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ method: name, args }),
  });
  const text = await res.text();
  let data: any = {};
  if (text) {
    try { data = JSON.parse(text); } catch { data = { error: text }; }
  }
  if (!res.ok || data?.error) {
    throw new Error(data?.error || `Permintaan ${name} gagal (HTTP ${res.status})`);
  }
  return data?.result as T;
}

async function call<T>(name: string, ...args: any[]): Promise<T> {
  if (!isDesktopApp()) return rpc<T>(name, args);
  const app = (window as any)?.go?.main?.App;
  if (!app?.[name]) throw new Error(`binding ${name} tidak tersedia`);
  return (await app[name](...args)) as T;
}

export async function getStatus(): Promise<Status> {
  return call<Status>('GetStatus');
}

export async function pingBackend(): Promise<string> {
  return call<string>('PingBackend');
}

/** Menyambung ulang ke TiDB Cloud tanpa menutup aplikasi. */
export const reconnectDb = () => call<{ ok: boolean; db_error?: string }>('ReconnectDB');

export async function listArsip(): Promise<any[]> {
  return call<any[]>('ListArsip');
}

export async function listArsipDetail(): Promise<any[]> {
  return call<any[]>('ListArsipDetail');
}

export async function listPeminjaman(): Promise<any[]> {
  return call<any[]>('ListPeminjaman');
}

export async function listPemberkasan(): Promise<any[]> {
  return call<any[]>('ListPemberkasan');
}

export async function listPemusnahan(): Promise<any[]> {
  return call<any[]>('ListPemusnahan');
}

export async function listPenyusutan(): Promise<any[]> {
  return call<any[]>('ListPenyusutan');
}

export async function listRetensiExpiring(days: number): Promise<any[]> {
  return call<any[]>('ListRetensiExpiring', days);
}

export async function listRoles(): Promise<any[]> {
  return call<any[]>('ListRoles');
}

export async function listActivityLogs(): Promise<any[]> {
  return call<any[]>('ListActivityLogs');
}

export async function listUsers(): Promise<any[]> {
  return call<any[]>('ListUsers');
}

export async function createPeminjaman(arsipId: string, userId: string, keperluan: string, tanggalPinjam: string, tanggalKembaliRencana: string): Promise<Record<string, any>> {
  return call<Record<string, any>>('CreatePeminjaman', arsipId, userId, keperluan, tanggalPinjam, tanggalKembaliRencana);
}

export async function createArsip(nomor: string, nama: string, uraian: string, status: string, kelas: string, unit: string, lokasi: string, nilai: number): Promise<Record<string, any>> {
  return call<Record<string, any>>('CreateArsip', nomor, nama, uraian, status, kelas, unit, lokasi, nilai);
}

export async function getDashboardStats(): Promise<Record<string, any>> {
  return call<Record<string, any>>('GetDashboardStats');
}

export async function getArsipGrowth(): Promise<Array<Record<string, any>>> {
  return call<Array<Record<string, any>>>('GetArsipGrowth');
}

export async function getBlockchainVerify(): Promise<Record<string, any>> {
  return call<Record<string, any>>('GetBlockchainVerify');
}

export async function getDashboardExtras(): Promise<Record<string, any>> {
  return call<Record<string, any>>('GetDashboardExtras');
}

export async function getMasterOptions(): Promise<Record<string, any[]>> {
  return call<Record<string, any[]>>('GetMasterOptions');
}

/** Memaksa backend mengambil ulang data master (tanpa menutup aplikasi). */
export async function refreshMasterOptions(): Promise<Record<string, any[]>> {
  return call<Record<string, any[]>>('RefreshMasterOptions');
}

export async function getProfile(): Promise<Profile> {
  return call<Profile>('GetProfile');
}

/** Hak efektif sesi: dipakai untuk memfilter menu dan tombol aksi. */
export const getMyPermissions = () => call<AccessContext>('GetMyPermissions');
export const canDo = (name: string) => call<boolean>('CanDo', name);

/* ── Autentikasi ─────────────────────────────────────────────────────────── */

export async function login(username: string, password: string): Promise<Profile> {
  if (!isDesktopApp()) {
    const res = await fetch('/api/login', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    });
    const text = await res.text();
    let data: any = {};
    if (text) {
      try { data = JSON.parse(text); } catch { data = { error: text }; }
    }
    if (!res.ok || data?.error) throw new Error(data?.error || `Login gagal (HTTP ${res.status})`);
    return data as Profile;
  }
  return call<Profile>('Login', username, password);
}

export async function logout(): Promise<void> {
  if (!isDesktopApp()) {
    await fetch('/api/logout', { method: 'POST', credentials: 'same-origin' }).catch(() => undefined);
    return;
  }
  const app = (window as any)?.go?.main?.App;
  if (app?.Logout) await app.Logout();
}

/* ── Bantuan berkas untuk versi website ──────────────────────────────────── */

function triggerDownload(filename: string, content: string, mime: string) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 5000);
}

function pickFile(accept: string): Promise<File | null> {
  return new Promise((resolve) => {
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = accept;
    input.style.position = 'fixed';
    input.style.left = '-9999px';
    document.body.appendChild(input);
    let settled = false;
    const done = (file: File | null) => {
      if (settled) return;
      settled = true;
      input.remove();
      resolve(file);
    };
    input.addEventListener('change', () => done(input.files?.[0] ?? null));
    // Dialog dibatalkan tidak memicu change — pakai sinyal fokus kembali.
    window.addEventListener('focus', () => {
      window.setTimeout(() => { if (!input.files?.length) done(null); }, 500);
    }, { once: true });
    input.click();
  });
}

function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(reader.error ?? new Error('gagal membaca berkas'));
    reader.readAsDataURL(file);
  });
}

/** Menutup aplikasi desktop (tidak melakukan apa pun di versi website). */
export const quitApp = () => (isDesktopApp() ? call<void>('QuitApp') : Promise.resolve());

/* ── Pembaruan aplikasi (khusus desktop) ── */
export interface UpdateInfo {
  hasUpdate: boolean;
  current?: string;
  latest?: string;
  rawTag?: string;
  notes?: string;
  htmlURL?: string;
  assetName?: string;
  downloadURL?: string;
  sha256?: string;
  size?: number;
  publishedAt?: string;
  error?: string;
}

export const getUpdateInfo = () => call<UpdateInfo>('GetUpdateInfo');
export const applyUpdate = (downloadURL: string, sha256: string) => {
  if (!isDesktopApp()) {
    return Promise.reject(new Error('pembaruan aplikasi desktop tidak tersedia pada versi website'));
  }
  return call<{ ok: boolean; restarting: boolean }>('ApplyUpdate', downloadURL, sha256);
};
export const restartApp = () => (isDesktopApp() ? call<void>('RestartApp') : Promise.resolve());
export const appVersion = () => call<string>('AppVersion');

/* ── Modul arsip dan master data ─────────────────────────────────────────── */

export const createArsipFull = (input: Record<string, any>) => call<Record<string, any>>('CreateArsipFull', input);
export const updateArsip = (id: string, input: Record<string, any>) => call<Record<string, any>>('UpdateArsip', id, input);
export const deleteArsip = (id: string) => call<void>('DeleteArsip', id);

/**
 * Unggah berkas digital arsip.
 * Desktop: membuka dialog pilih berkas Wails.
 * Website: memilih berkas lewat browser lalu mengunggah langsung ke object
 * storage (presigned PUT) atau lewat API bila cloud belum dikonfigurasi.
 */
export async function uploadArsipDigital(id: string, file?: File): Promise<Record<string, any>> {
  if (isDesktopApp()) {
    // Tanpa berkas: dialog pilih berkas Wails. Dengan berkas (mis. dari form
    // tambah arsip): kirim isinya langsung agar tidak membuka dialog lagi.
    if (!file) return call<Record<string, any>>('UploadArsipDigital', id);
    const dataBase64 = await fileToBase64(file);
    return call<Record<string, any>>('UploadArsipDigitalData', id, file.name, dataBase64);
  }

  const picked = file ?? (await pickFile('*/*'));
  if (!picked) return { cancelled: true };

  let prep: any = null;
  try {
    prep = await call<Record<string, any>>('PrepareArsipDigitalUpload', id, picked.name);
  } catch {
    prep = null;
  }
  if (prep?.uploadURL && prep?.ref) {
    try {
      const put = await fetch(String(prep.uploadURL), {
        method: 'PUT',
        body: picked,
        headers: picked.type ? { 'Content-Type': picked.type } : undefined,
      });
      if (put.ok) {
        return call<Record<string, any>>('FinalizeArsipDigitalUpload', id, picked.name, String(prep.ref));
      }
    } catch {
      /* CORS/objek storage tidak dapat dihubungi — coba jalur API. */
    }
  }
  if (picked.size > 4 * 1024 * 1024) {
    throw new Error(
      'Unggahan langsung ke object storage gagal dan berkas melebihi batas 4 MB jalur API. ' +
      'Periksa konfigurasi CORS bucket agar unggahan besar berhasil.',
    );
  }
  const dataBase64 = await fileToBase64(picked);
  return call<Record<string, any>>('UploadArsipDigitalData', id, picked.name, dataBase64);
}

export const uploadArsipDigitalData = (id: string, filename: string, dataBase64: string) =>
  call<Record<string, any>>('UploadArsipDigitalData', id, filename, dataBase64);
export const deleteArsipDigital = (id: string) => call<Record<string, any>>('DeleteArsipDigital', id);
export const moveArsip = (ids: string[], lokasiId: string) => call<Record<string, any>>('MoveArsip', ids, lokasiId);

/**
 * Buka berkas digital arsip.
 * Desktop: membuka aplikasi default OS melalui Wails.
 * Website: membuka tautan (presigned S3 atau endpoint /api/digital) di tab baru.
 */
export async function openArsipDigital(id: string): Promise<Record<string, any>> {
  if (isDesktopApp()) return call<Record<string, any>>('OpenArsipDigital', id);
  const link = await call<Record<string, any>>('GetArsipDigitalLink', id);
  const url = String(link?.url ?? '');
  if (!url) throw new Error('tautan berkas digital tidak tersedia');
  const a = document.createElement('a');
  a.href = url;
  a.target = '_blank';
  a.rel = 'noopener';
  document.body.appendChild(a);
  a.click();
  a.remove();
  return link;
}

export const saveUnitKerja = (id: string, nama: string) => call<Record<string, any>>('SaveUnitKerja', id, nama);
export const deleteUnitKerja = (id: string) => call<void>('DeleteUnitKerja', id);
export const saveLokasiArsip = (input: Record<string, any>) => call<Record<string, any>>('SaveLokasiArsip', input);
export const deleteLokasiArsip = (id: string) => call<void>('DeleteLokasiArsip', id);
export const saveKodeKlasifikasi = (input: Record<string, any>) => call<Record<string, any>>('SaveKodeKlasifikasi', input);
export const deleteKodeKlasifikasi = (id: string) => call<void>('DeleteKodeKlasifikasi', id);
export const saveJenisArsip = (input: Record<string, any>) => call<Record<string, any>>('SaveJenisArsip', input);
export const deleteJenisArsip = (id: string) => call<void>('DeleteJenisArsip', id);
export const saveRole = (input: Record<string, any>) => call<Record<string, any>>('SaveRole', input);
export const deleteRole = (id: string) => call<void>('DeleteRole', id);
export const getRolePermissions = (roleId: string) => call<Record<string, any>>('GetRolePermissions', roleId);
export const saveRolePermissions = (roleId: string, permissionIds: string[]) =>
  call<Record<string, any>>('SaveRolePermissions', roleId, permissionIds);
export const listPermissions = () => call<any[]>('ListPermissions');
export const savePermission = (input: Record<string, any>) => call<Record<string, any>>('SavePermission', input);
export const deletePermission = (id: string) => call<void>('DeletePermission', id);
export const refreshPermissions = () => call<{ created: number; granted: number }>('RefreshPermissions');
export const saveUser = (input: Record<string, any>) => call<Record<string, any>>('SaveUser', input);
export const deleteUser = (id: string) => call<void>('DeleteUser', id);

export const savePemberkasan = (input: Record<string, any>) => call<Record<string, any>>('SavePemberkasan', input);
export const deletePemberkasan = (id: string) => call<void>('DeletePemberkasan', id);
export const assignArsipToPemberkasan = (ids: string[], pemberkasanId: string) => call<Record<string, any>>('AssignArsipToPemberkasan', ids, pemberkasanId);
export const updatePeminjamanStatus = (id: string, status: string, catatan: string) => call<void>('UpdatePeminjamanStatus', id, status, catatan);
export const createPeminjamanFull = (input: Record<string, any>) => call<Record<string, any>>('CreatePeminjamanFull', input);
export const createPemusnahan = (ids: string[], namaKegiatan: string, alasan: string) => call<Record<string, any>>('CreatePemusnahan', ids, namaKegiatan, alasan);
export const updatePemusnahanStatus = (id: string, status: string, catatan: string) => call<void>('UpdatePemusnahanStatus', id, status, catatan);

export const listJadwalRetensi = () => call<any[]>('ListJadwalRetensi');
export const saveJadwalRetensi = (input: Record<string, any>) => call<Record<string, any>>('SaveJadwalRetensi', input);
export const deleteJadwalRetensi = (id: string) => call<void>('DeleteJadwalRetensi', id);
export const prosesJadwalRetensi = (id: string) => call<Record<string, any>>('ProsesJadwalRetensi', id);

export const getSettings = () => call<Record<string, any>>('GetSettings');
export const saveSettings = (updates: Record<string, any>) => call<Record<string, any>>('SaveSettings', updates);
export const getSyncStatus = () => call<Record<string, any>>('GetSyncStatus');
export const runSyncNow = () => call<Record<string, any>>('RunSyncNow');

export const listBackupLogs = () => call<any[]>('ListBackupLogs');

/** Backup database: desktop memakai dialog simpan, website mengunduh .sql. */
export async function createBackup(): Promise<Record<string, any>> {
  if (isDesktopApp()) return call<Record<string, any>>('CreateBackup');
  const res = await call<Record<string, any>>('CreateBackupText');
  triggerDownload(String(res?.filename ?? 'simarc_backup.sql'), String(res?.content ?? ''), 'application/sql');
  return { ...res, saved: true };
}

/** Restore database: desktop memakai dialog buka, website memilih berkas. */
export async function restoreBackup(): Promise<Record<string, any>> {
  if (isDesktopApp()) return call<Record<string, any>>('RestoreBackup');
  const file = await pickFile('.sql,text/plain,application/sql');
  if (!file) return { cancelled: true };
  const dataBase64 = await fileToBase64(file);
  return call<Record<string, any>>('RestoreBackupText', dataBase64);
}

/** Ekspor CSV: desktop memakai dialog simpan, website mengunduh berkas. */
export async function exportArsipCSV(): Promise<Record<string, any>> {
  if (isDesktopApp()) return call<Record<string, any>>('ExportArsipCSV');
  const res = await call<Record<string, any>>('ExportArsipCSVText');
  triggerDownload(String(res?.filename ?? 'arsip.csv'), String(res?.content ?? ''), 'text/csv;charset=utf-8');
  return { ...res, saved: true };
}

/** Impor CSV: desktop memakai dialog buka, website memilih berkas. */
export async function importArsipCSV(): Promise<Record<string, any>> {
  if (isDesktopApp()) return call<Record<string, any>>('ImportArsipCSV');
  const file = await pickFile('.csv,text/csv');
  if (!file) return { cancelled: true };
  const content = await file.text();
  return call<Record<string, any>>('ImportArsipCSVText', content);
}

export const generateQrDataUrl = (text: string, size = 220) => call<string>('GenerateQrDataURL', text, size);

/**
 * OCR gambar arsip.
 * Desktop: dialog berkas + tesseract di mesin lokal.
 * Website: OCR berjalan di browser (tesseract.js) sehingga tidak bergantung
 * pada biner tesseract di server hosting.
 */
export async function extractOcrFromFile(): Promise<Record<string, any>> {
  if (isDesktopApp()) return call<Record<string, any>>('ExtractOcrFromFile');
  const file = await pickFile('image/*');
  if (!file) return { cancelled: true };
  try {
    const tesseract: any = await import('tesseract.js');
    const worker = await tesseract.createWorker('ind+eng');
    try {
      const { data } = await worker.recognize(file);
      const text = String(data?.text ?? '');
      return {
        file: file.name,
        text,
        chars: text.length,
        words: text.trim() ? text.trim().split(/\s+/).length : 0,
        success: true,
      };
    } finally {
      await worker.terminate();
    }
  } catch (e) {
    // Cadangan: OCR server bila biner tesseract tersedia pada deployment.
    const dataBase64 = await fileToBase64(file);
    try {
      return await call<Record<string, any>>('ExtractOcrData', file.name, dataBase64);
    } catch {
      throw e;
    }
  }
}

export const updateProfile = (name: string) => call<Record<string, any>>('UpdateProfile', name);
export const changePassword = (oldPassword: string, newPassword: string) => call<void>('ChangePassword', oldPassword, newPassword);
export const getArsipWindowStats = () => call<Record<string, any>>('GetArsipWindowStats');
export const queryArsipLaporan = (unitId: string, kodeId: string, lokasiId: string, status: string) => call<any[]>('QueryArsipLaporan', unitId, kodeId, lokasiId, status);
