/**
 * RolesPage — Manajemen Role: daftar role & hak akses (CRUD lengkap).
 */
import React, { useCallback, useEffect, useState } from 'react';
import { listRoles, saveRole, deleteRole, canDo, refreshPermissions } from '../lib/bindings';
import { useToast } from '../lib/toast';
import { FormModal } from '../components/FormModal';
import { RolePermissionsModal } from '../components/RolePermissionsModal';

const nf = new Intl.NumberFormat('id-ID');

export const RolesPage: React.FC = () => {
  const { push } = useToast();
  const [rows, setRows] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const perPage = 10;
  const [formOpen, setFormOpen] = useState(false);
  const [target, setTarget] = useState<any | null>(null);
  const [permissionTarget, setPermissionTarget] = useState<any | null>(null);
  const [canManage, setCanManage] = useState(false);
  const [canSync, setCanSync] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const r = await listRoles();
      setRows(Array.isArray(r) ? r : []);
      setError(null);
    } catch (e) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  useEffect(() => {
    let alive = true;
    Promise.all([canDo('role.manage'), canDo('permission.manage')])
      .then(([manage, sync]) => {
        if (!alive) return;
        setCanManage(Boolean(manage));
        setCanSync(Boolean(sync));
      })
      .catch(() => undefined);
    return () => { alive = false; };
  }, []);

  const syncPermissions = async () => {
    if (!canSync) return;
    try {
      const res = await refreshPermissions();
      push('success', `Katalog izin siap (${res?.created ?? 0} izin baru, ${res?.granted ?? 0} hak awal)`);
      await load();
    } catch (e) {
      push('danger', `Gagal menyelaraskan izin: ${e}`);
    }
  };

  const filtered = [...rows].sort((x, y) => String(y.created ?? '').localeCompare(String(x.created ?? '')));
  const totalPages = Math.max(1, Math.ceil(filtered.length / perPage));
  const curPage = Math.min(page, totalPages);
  const pageRows = filtered.slice((curPage - 1) * perPage, curPage * perPage);
  const startIdx = (curPage - 1) * perPage;

  const submit = async (v: Record<string, any>) => {
    setBusy(true);
    try {
      await saveRole({ ...v, id: target?.id ?? '' });
      push('success', target ? 'Role berhasil diperbarui' : 'Role berhasil ditambahkan');
      setFormOpen(false);
      setTarget(null);
      await load();
    } finally {
      setBusy(false);
    }
  };

  const remove = async (row: any) => {
    if (!window.confirm(`Hapus role "${row.name}"?`)) return;
    try {
      await deleteRole(row.id);
      push('success', 'Role berhasil dihapus');
      await load();
    } catch (e) {
      push('danger', `Gagal menghapus: ${e}`);
    }
  };

  return (
    <div className="container-fluid py-3 py-xl-4">
      <div className="role-hero">
        <div className="d-flex justify-content-between align-items-start flex-wrap gap-3">
          <div>
            <div className="hero-title"><i className="bi bi-shield-check me-2"></i>Kontrol Akses &amp; Keamanan</div>
            <div className="hero-sub">Kelola role dan izin akses pengguna untuk menjaga integritas data kearsipan.</div>
          </div>
          <div className="d-flex gap-2">
            {canSync && (
              <button type="button" className="btn btn-light btn-sm rounded-pill fw-800 px-3" style={{ fontSize: '0.75rem' }} onClick={() => void syncPermissions()} title="Sinkronkan izin bawaan">
                <i className="bi bi-arrow-repeat me-1"></i>Sinkronkan Izin
              </button>
            )}
            {canManage && (
              <button type="button" className="btn btn-light btn-sm rounded-pill fw-800 px-3" style={{ fontSize: '0.75rem' }} onClick={() => { setTarget(null); setFormOpen(true); }} title="Tambah role">
                <i className="bi bi-plus-lg"></i>
              </button>
            )}
          </div>
        </div>
      </div>

      <div className="card fade-up-d2">
        <div className="card-header d-flex justify-content-between align-items-center" style={{ padding: '0.85rem 1.25rem' }}>
          <h5 className="fw-800 mb-0" style={{ fontSize: '0.9rem' }}><i className="bi bi-shield-check text-primary me-2"></i>Daftar Role</h5>
        </div>
        <div className="card-body" style={{ padding: '1.25rem' }}>
          {loading ? (
            <div className="text-center py-5"><div className="text-muted"><i className="bi bi-arrow-repeat d-block mb-2" style={{ fontSize: '2rem', opacity: 0.3 }}></i><h6 className="fw-700">Memuat data role…</h6></div></div>
          ) : error ? (
            <div className="empty-state py-4"><i className="bi bi-exclamation-triangle empty-icon"></i><p className="empty-title">Gagal Memuat Data</p><p className="empty-desc">{error}</p></div>
          ) : filtered.length === 0 ? (
            <div className="empty-state py-4"><i className="bi bi-inbox empty-icon"></i><p className="empty-title">Belum Ada Role</p><p className="empty-desc">Tidak ada data role</p></div>
          ) : (
            <div className="table-responsive">
              <table className="table table-hover table-premium datatable">
                <thead className="sticky-top">
                  <tr>
                    <th style={{ width: 44 }} className="text-center">#</th>
                    <th>Nama Role</th>
                    <th>Nama Tampilan</th>
                    <th>Keterangan</th>
                    <th style={{ width: 90 }} className="text-center">Izin</th>
                    <th style={{ width: 140 }}>Dibuat</th>
                    <th style={{ width: 170 }} className="text-center">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {pageRows.map((r, idx) => (
                    <tr key={r.id}>
                      <td className="text-center text-muted fw-700 small">{startIdx + idx + 1}</td>
                      <td><span className="fw-800 font-monospace" style={{ fontSize: '0.8rem' }}>{r.name}</span></td>
                      <td className="fw-600">{r.namaRole || '—'}</td>
                      <td><span className="small text-muted">{r.keterangan || '—'}</span></td>
                      <td className="text-center">
                        <span className="badge bg-info-subtle text-info-emphasis border border-info-subtle rounded-pill">
                          {nf.format(Number(r.permissionCount ?? 0))}
                        </span>
                      </td>
                      <td><span className="small fw-600" style={{ color: 'var(--ink-3)' }}>{r.created || '—'}</span></td>
                      <td className="text-center"><div className="btn-crud-group">
                        {canManage && (
                          <button type="button" className="btn-crud btn-crud-edit" title="Atur Hak Akses" onClick={() => setPermissionTarget(r)}><i className="bi bi-key"></i></button>
                        )}
                        {canManage && (
                          <button type="button" className="btn-crud btn-crud-edit" title="Ubah" onClick={() => { setTarget(r); setFormOpen(true); }}><i className="bi bi-pencil"></i></button>
                        )}
                        {canManage && !r.isBuiltin && (
                          <button type="button" className="btn-crud btn-crud-del" title="Hapus" onClick={() => void remove(r)}><i className="bi bi-trash"></i></button>
                        )}
                      </div></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
        <div className="d-flex justify-content-between align-items-center px-3 py-2 border-top flex-wrap gap-2 mt-2" style={{ background: 'var(--surface)', borderRadius: '0 0 var(--r-lg) var(--r-lg)' }}>
          <small className="text-muted fw-600">Menampilkan <strong>{nf.format(filtered.length)}</strong> role · Halaman <strong>{curPage}</strong> dari <strong>{totalPages}</strong></small>
          {totalPages > 1 && (
            <nav><ul className="pagination pagination-sm mb-0">
              <li className={`page-item${curPage <= 1 ? ' disabled' : ''}`}><a className="page-link" href="#" onClick={(e) => { e.preventDefault(); setPage(Math.max(1, curPage - 1)); }} title="Sebelum"><i className="bi bi-chevron-left"></i></a></li>
              {Array.from({ length: totalPages }, (_, i) => i + 1).map((pn) => (
                <li key={pn} className={`page-item${pn === curPage ? ' active' : ''}`}><a className="page-link" href="#" onClick={(e) => { e.preventDefault(); setPage(pn); }}>{pn}</a></li>
              ))}
              <li className={`page-item${curPage >= totalPages ? ' disabled' : ''}`}><a className="page-link" href="#" onClick={(e) => { e.preventDefault(); setPage(Math.min(totalPages, curPage + 1)); }} title="Berikut"><i className="bi bi-chevron-right"></i></a></li>
            </ul></nav>
          )}
        </div>
      </div>

      <FormModal
        open={formOpen}
        title={target ? 'Ubah Role' : 'Tambah Role'}
        subtitle="Role dan hak akses pengguna"
        icon="shield-check"
        fields={[
          {
            key: 'name', label: 'Nama Role (kode)', required: true, placeholder: 'contoh: admin',
            disabled: Boolean(target?.isBuiltin),
            help: target?.isBuiltin ? 'Nama role bawaan tidak dapat diganti.' : undefined,
          },
          { key: 'namaRole', label: 'Nama Tampilan', placeholder: 'contoh: Administrator' },
          { key: 'keterangan', label: 'Keterangan', type: 'textarea', rows: 2, placeholder: 'Deskripsi hak akses…' },
        ]}
        initial={target ? { name: target.name ?? '', namaRole: target.namaRole ?? '', keterangan: target.keterangan ?? '' } : undefined}
        busy={busy}
        submitLabel={target ? 'Simpan Perubahan' : 'Tambah Role'}
        onClose={() => { if (!busy) { setFormOpen(false); setTarget(null); } }}
        onSubmit={submit}
      />

      <RolePermissionsModal
        open={Boolean(permissionTarget)}
        role={permissionTarget}
        onClose={() => setPermissionTarget(null)}
        onSaved={() => void load()}
      />
    </div>
  );
};
