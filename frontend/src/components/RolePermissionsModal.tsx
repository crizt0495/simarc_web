/**
 * RolePermissionsModal — pilih izin efektif untuk sebuah role.
 * Memakai gaya modal `.sm*` yang sama dengan seluruh modul CRUD SIMARC.
 */
import React, { useEffect, useMemo, useState } from 'react';
import { getRolePermissions, listPermissions, saveRolePermissions } from '../lib/bindings';
import { useToast } from '../lib/toast';

type Perm = {
  id: string;
  name: string;
  label: string;
  module: string;
  description: string;
  isActive: boolean;
  builtin: boolean;
  roleCount: number;
};

export interface RolePermissionsModalProps {
  open: boolean;
  role: any | null;
  onClose: () => void;
  onSaved?: () => void;
}

export const RolePermissionsModal: React.FC<RolePermissionsModalProps> = ({
  open, role, onClose, onSaved,
}) => {
  const { push } = useToast();
  const roleId = String(role?.id ?? '');
  const [permissions, setPermissions] = useState<Perm[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open || !roleId) return;
    let alive = true;
    setLoading(true);
    setError(null);
    setSearch('');
    (async () => {
      try {
        const [all, assigned] = await Promise.all([
          listPermissions(),
          getRolePermissions(roleId),
        ]);
        if (!alive) return;
        setPermissions(Array.isArray(all) ? all : []);
        const ids = assigned?.permissionIds;
        setSelected(new Set(Array.isArray(ids) ? ids.map(String) : []));
      } catch (e) {
        if (alive) setError(String(e));
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => { alive = false; };
  }, [open, roleId]);

  const groups = useMemo(() => {
    const q = search.trim().toLowerCase();
    const matched = permissions.filter((p) => !q ||
      `${p.label} ${p.name} ${p.module} ${p.description}`.toLowerCase().includes(q));
    const map = new Map<string, Perm[]>();
    matched.forEach((p) => {
      const module = p.module || 'Lainnya';
      if (!map.has(module)) map.set(module, []);
      map.get(module)!.push(p);
    });
    return Array.from(map.entries()).sort((a, b) => a[0].localeCompare(b[0], 'id'));
  }, [permissions, search]);

  if (!open || !role) return null;

  const toggle = (p: Perm) => {
    if (!p.isActive) return;
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(p.id)) next.delete(p.id); else next.add(p.id);
      return next;
    });
  };

  const toggleGroup = (items: Perm[], choose: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      items.filter((p) => p.isActive).forEach((p) => {
        if (choose) next.add(p.id); else next.delete(p.id);
      });
      return next;
    });
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      const res = await saveRolePermissions(roleId, Array.from(selected));
      push('success', `Hak akses role "${role.name}" berhasil disimpan (${res?.count ?? selected.size} izin)`);
      onClose();
      onSaved?.();
    } catch (e) {
      setError(String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="sm sm-show sm-xl" role="dialog" aria-modal="true" aria-label="Hak akses role">
      <div className="sm-overlay sm-show" onClick={busy ? undefined : onClose} />
      <div className="sm-dialog">
        <div className="sm-content">
          <div className="sm-header">
            <div className="sm-header-left">
              <div className="sm-icon sm-icon-primary"><i className="bi bi-key" /></div>
              <div className="sm-title-group">
                <h5 className="sm-title">Hak Akses Role</h5>
                <p className="sm-subtitle">{role.namaRole || role.name} · {role.name}</p>
              </div>
            </div>
            <button type="button" className="sm-btn-close" onClick={onClose} disabled={busy} aria-label="Tutup">
              <i className="bi bi-x" />
            </button>
          </div>

          <div className="sm-body">
            {error && (
              <div className="alert alert-danger py-2 px-3 mb-3 small" role="alert">
                <i className="bi bi-exclamation-triangle-fill me-2" />{error}
              </div>
            )}
            <div className="d-flex justify-content-between align-items-center gap-2 flex-wrap mb-3">
              <div className="input-group" style={{ maxWidth: 360 }}>
                <span className="input-group-text"><i className="bi bi-search" /></span>
                <input
                  className="form-control form-control-sm"
                  placeholder="Cari izin…"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </div>
              <span className="badge bg-primary-subtle text-primary-emphasis border border-primary-subtle rounded-pill">
                {selected.size} izin dipilih
              </span>
            </div>

            {loading ? (
              <div className="text-center py-5 text-muted">
                <i className="bi bi-arrow-repeat d-block mb-2" style={{ fontSize: '1.8rem', opacity: 0.4 }} />
                <span className="small fw-600">Memuat katalog izin…</span>
              </div>
            ) : groups.length === 0 ? (
              <div className="empty-state py-4">
                <i className="bi bi-inbox empty-icon" />
                <p className="empty-title">Tidak Ada Izin</p>
                <p className="empty-desc">Sesuaikan kata kunci atau sinkronkan katalog izin bawaan.</p>
              </div>
            ) : (
              <div style={{ maxHeight: '52vh', overflowY: 'auto', paddingRight: 4 }}>
                {groups.map(([module, items]) => {
                  const active = items.filter((p) => p.isActive);
                  const allSelected = active.length > 0 && active.every((p) => selected.has(p.id));
                  return (
                    <div className="mb-3" key={module}>
                      <div className="d-flex justify-content-between align-items-center mb-2">
                        <h6 className="fw-800 mb-0" style={{ fontSize: '0.78rem', letterSpacing: '.03em' }}>
                          {module.toUpperCase()}
                        </h6>
                        <button
                          type="button"
                          className="btn btn-link btn-sm p-0 text-decoration-none"
                          onClick={() => toggleGroup(active, !allSelected)}
                          disabled={busy || active.length === 0}
                          style={{ fontSize: '0.72rem' }}
                        >
                          {allSelected ? 'Hapus semua' : 'Pilih semua'}
                        </button>
                      </div>
                      <div className="row g-2">
                        {items.map((p) => (
                          <div className="col-md-6" key={p.id}>
                            <label
                              className={`d-flex gap-2 align-items-start p-2 rounded border ${selected.has(p.id) ? 'border-primary bg-primary-subtle' : ''}`}
                              style={{ cursor: p.isActive ? 'pointer' : 'not-allowed', opacity: p.isActive ? 1 : 0.55 }}
                            >
                              <input
                                className="form-check-input mt-1"
                                type="checkbox"
                                checked={selected.has(p.id)}
                                onChange={() => toggle(p)}
                                disabled={!p.isActive || busy}
                              />
                              <span className="flex-grow-1">
                                <span className="d-block fw-700 small">{p.label || p.name}</span>
                                <span className="d-block text-muted" style={{ fontSize: '0.68rem' }}>
                                  <code>{p.name}</code>{p.builtin ? ' · bawaan' : ''}
                                </span>
                                {p.description && (
                                  <span className="d-block text-muted" style={{ fontSize: '0.68rem' }}>{p.description}</span>
                                )}
                              </span>
                            </label>
                          </div>
                        ))}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div className="sm-footer">
            <button type="button" className="sm-btn sm-btn-cancel" onClick={onClose} disabled={busy}>
              <i className="bi bi-x-lg me-1" />Batal
            </button>
            <button type="button" className="sm-btn sm-btn-confirm" onClick={() => void save()} disabled={busy || loading}>
              {busy ? <i className="bi bi-arrow-repeat me-1" /> : <i className="bi bi-check-lg me-1" />}
              Simpan Hak Akses
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};

export default RolePermissionsModal;
