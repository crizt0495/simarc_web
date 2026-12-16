/**
 * PermissionsPage — katalog izin SIMARC: lihat, tambah, ubah, nonaktifkan,
 * dan sinkronkan izin bawaan. Perubahan hak per role dilakukan di RolesPage.
 */
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  canDo, deletePermission, listPermissions, refreshPermissions, savePermission,
} from '../lib/bindings';
import { useToast } from '../lib/toast';
import { FormModal } from '../components/FormModal';

const nf = new Intl.NumberFormat('id-ID');

export const PermissionsPage: React.FC = () => {
  const { push } = useToast();
  const [rows, setRows] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [canManage, setCanManage] = useState(false);
  const [search, setSearch] = useState('');
  const [module, setModule] = useState('');
  const [page, setPage] = useState(1);
  const perPage = 10;
  const [formOpen, setFormOpen] = useState(false);
  const [target, setTarget] = useState<any | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const r = await listPermissions();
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
    canDo('permission.manage').then((v) => { if (alive) setCanManage(Boolean(v)); }).catch(() => undefined);
    return () => { alive = false; };
  }, []);

  const modules = useMemo(() => {
    const set = new Set<string>();
    rows.forEach((r) => set.add(String(r.module || 'Lainnya')));
    return Array.from(set).sort((a, b) => a.localeCompare(b, 'id'));
  }, [rows]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return rows.filter((r) => {
      if (module && String(r.module || 'Lainnya') !== module) return false;
      if (!q) return true;
      return `${r.label} ${r.name} ${r.module} ${r.description}`.toLowerCase().includes(q);
    }).sort((a, b) => {
      const ma = String(a.module || '').localeCompare(String(b.module || ''), 'id');
      return ma !== 0 ? ma : String(a.name || '').localeCompare(String(b.name || ''), 'id');
    });
  }, [rows, search, module]);

  const totalPages = Math.max(1, Math.ceil(filtered.length / perPage));
  const curPage = Math.min(page, totalPages);
  const pageRows = filtered.slice((curPage - 1) * perPage, curPage * perPage);
  const startIdx = (curPage - 1) * perPage;

  const submit = async (v: Record<string, any>) => {
    setBusy(true);
    try {
      await savePermission({
        ...v,
        id: target?.id ?? '',
        name: v.name || target?.name || '',
      });
      push('success', target ? 'Izin berhasil diperbarui' : 'Izin berhasil ditambahkan');
      setFormOpen(false);
      setTarget(null);
      await load();
    } finally {
      setBusy(false);
    }
  };

  const remove = async (row: any) => {
    if (!window.confirm(`Hapus izin "${row.name}"?`)) return;
    try {
      await deletePermission(row.id);
      push('success', 'Izin berhasil dihapus');
      await load();
    } catch (e) {
      push('danger', `Gagal menghapus: ${e}`);
    }
  };

  const sync = async () => {
    try {
      const res = await refreshPermissions();
      push('success', `Sinkronisasi selesai (${res?.created ?? 0} izin baru, ${res?.granted ?? 0} hak awal)`);
      await load();
    } catch (e) {
      push('danger', `Gagal menyinkronkan izin: ${e}`);
    }
  };

  return (
    <div className="container-fluid py-3 py-xl-4">
      <div className="role-hero">
        <div className="d-flex justify-content-between align-items-start flex-wrap gap-3">
          <div>
            <div className="hero-title"><i className="bi bi-key me-2"></i>Katalog Hak Akses</div>
            <div className="hero-sub">Kelola izin menu dan aksi yang dapat diberikan kepada role petugas.</div>
          </div>
          <div className="d-flex gap-2">
            {canManage && (
              <button type="button" className="btn btn-light btn-sm rounded-pill fw-800 px-3" style={{ fontSize: '0.75rem' }} onClick={() => void sync()}>
                <i className="bi bi-arrow-repeat me-1"></i>Sinkronkan Izin
              </button>
            )}
            {canManage && (
              <button type="button" className="btn btn-light btn-sm rounded-pill fw-800 px-3" style={{ fontSize: '0.75rem' }} onClick={() => { setTarget(null); setFormOpen(true); }}>
                <i className="bi bi-plus-lg"></i>
              </button>
            )}
          </div>
        </div>
      </div>

      <div className="card fade-up-d2">
        <div className="card-header d-flex justify-content-between align-items-center flex-wrap gap-2" style={{ padding: '0.85rem 1.25rem' }}>
          <h5 className="fw-800 mb-0" style={{ fontSize: '0.9rem' }}><i className="bi bi-list-check text-primary me-2"></i>Daftar Izin</h5>
          <div className="d-flex gap-2">
            <input
              className="form-control form-control-sm"
              placeholder="Cari izin…"
              value={search}
              onChange={(e) => { setSearch(e.target.value); setPage(1); }}
              style={{ width: 200 }}
            />
            <select
              className="form-select form-select-sm"
              value={module}
              onChange={(e) => { setModule(e.target.value); setPage(1); }}
              style={{ width: 180 }}
            >
              <option value="">Semua modul</option>
              {modules.map((m) => <option key={m} value={m}>{m}</option>)}
            </select>
          </div>
        </div>
        <div className="card-body" style={{ padding: '1.25rem' }}>
          {loading ? (
            <div className="text-center py-5"><div className="text-muted"><i className="bi bi-arrow-repeat d-block mb-2" style={{ fontSize: '2rem', opacity: 0.3 }}></i><h6 className="fw-700">Memuat katalog izin…</h6></div></div>
          ) : error ? (
            <div className="empty-state py-4"><i className="bi bi-exclamation-triangle empty-icon"></i><p className="empty-title">Gagal Memuat Data</p><p className="empty-desc">{error}</p></div>
          ) : filtered.length === 0 ? (
            <div className="empty-state py-4"><i className="bi bi-inbox empty-icon"></i><p className="empty-title">Belum Ada Izin</p><p className="empty-desc">Tekan “Sinkronkan Izin” untuk memulihkan izin bawaan.</p></div>
          ) : (
            <div className="table-responsive">
              <table className="table table-hover table-premium datatable">
                <thead className="sticky-top">
                  <tr>
                    <th style={{ width: 44 }} className="text-center">#</th>
                    <th>Nama Izin</th>
                    <th>Label</th>
                    <th>Modul</th>
                    <th style={{ width: 90 }} className="text-center">Role</th>
                    <th style={{ width: 90 }} className="text-center">Status</th>
                    <th style={{ width: 110 }} className="text-center">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {pageRows.map((r, idx) => (
                    <tr key={r.id}>
                      <td className="text-center text-muted fw-700 small">{startIdx + idx + 1}</td>
                      <td>
                        <span className="fw-800 font-monospace" style={{ fontSize: '0.78rem' }}>{r.name}</span>
                        {r.builtin && <span className="badge bg-secondary-subtle text-secondary-emphasis ms-2" style={{ fontSize: '0.6rem' }}>bawaan</span>}
                      </td>
                      <td className="fw-600 small">{r.label || '—'}</td>
                      <td><span className="small text-muted">{r.module || '—'}</span></td>
                      <td className="text-center"><span className="badge bg-info-subtle text-info-emphasis border border-info-subtle rounded-pill">{nf.format(Number(r.roleCount ?? 0))}</span></td>
                      <td className="text-center">
                        <span className={`badge rounded-pill ${r.isActive ? 'bg-success-subtle text-success-emphasis border border-success-subtle' : 'bg-secondary-subtle text-secondary-emphasis'}`}>
                          {r.isActive ? 'Aktif' : 'Nonaktif'}
                        </span>
                      </td>
                      <td className="text-center"><div className="btn-crud-group">
                        {canManage && (
                          <button type="button" className="btn-crud btn-crud-edit" title="Ubah" onClick={() => { setTarget(r); setFormOpen(true); }}><i className="bi bi-pencil"></i></button>
                        )}
                        {canManage && !r.builtin && (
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
          <small className="text-muted fw-600">Menampilkan <strong>{nf.format(filtered.length)}</strong> izin · Halaman <strong>{curPage}</strong> dari <strong>{totalPages}</strong></small>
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
        title={target ? 'Ubah Izin' : 'Tambah Izin'}
        subtitle="Izin menu dan aksi aplikasi"
        icon="key"
        fields={[
          {
            key: 'name', label: 'Nama Izin (kunci)', required: true, placeholder: 'contoh: laporan.custom',
            disabled: Boolean(target?.builtin),
            help: target?.builtin ? 'Nama izin bawaan tidak dapat diganti.' : 'Huruf kecil, gunakan titik sebagai pemisah.',
          },
          { key: 'label', label: 'Label Tampilan', required: true, placeholder: 'contoh: Laporan Khusus' },
          { key: 'module', label: 'Modul', placeholder: 'contoh: Laporan', col: 6 },
          { key: 'menuIdentifier', label: 'Identifier Menu', placeholder: 'contoh: laporan/khusus', col: 6, help: 'Isi bila izin ini membuka menu.' },
          { key: 'description', label: 'Keterangan', type: 'textarea', rows: 2, placeholder: 'Deskripsi singkat izin…' },
          { key: 'isActive', label: 'Izin aktif', type: 'checkbox', col: 12 },
        ]}
        initial={target ? {
          name: target.name ?? '', label: target.label ?? '', module: target.module ?? '',
          menuIdentifier: target.menuIdentifier ?? '', description: target.description ?? '',
          isActive: Boolean(target.isActive),
        } : { isActive: true }}
        busy={busy}
        submitLabel={target ? 'Simpan Perubahan' : 'Tambah Izin'}
        onClose={() => { if (!busy) { setFormOpen(false); setTarget(null); } }}
        onSubmit={submit}
      />
    </div>
  );
};

export default PermissionsPage;
