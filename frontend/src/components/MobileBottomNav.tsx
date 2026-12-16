import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ITEM_BY_KEY, NAV_GROUPS, type PageKey } from './AppSidebar';
import { hasMenu, type AccessContext } from '../lib/permissions';

type Props = {
  page: string;
  access: AccessContext | null;
  onNavigate: (p: PageKey) => void;
  onLogout: () => void;
};

type Tab = { key: PageKey; label: string; icon: string; ident: string };

const PRIMARY: Tab[] = [
  { key: 'dashboard', label: 'Beranda', icon: 'bi-house-door-fill', ident: 'dashboard' },
  { key: 'arsip', label: 'Arsip', icon: 'bi-file-earmark-text-fill', ident: 'arsip' },
  { key: 'search', label: 'Cari', icon: 'bi-search', ident: 'search' },
  { key: 'peminjaman', label: 'Pinjam', icon: 'bi-journal-check', ident: 'peminjaman' },
];

export const MobileBottomNav: React.FC<Props> = ({ page, access, onNavigate, onLogout }) => {
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);

  const tabs = useMemo(() => {
    const allowed = PRIMARY.filter((t) => hasMenu(access, t.ident));
    // Selalu sisakan ruang untuk tombol "Lainnya"; kalau izin sangat terbatas,
    // tetap tampilkan Beranda sebagai fallback.
    if (allowed.length === 0) return [PRIMARY[0]];
    return allowed.slice(0, 4);
  }, [access]);

  const moreGroups = useMemo(() => {
    const primaryKeys = new Set(tabs.map((t) => t.key));
    return NAV_GROUPS.map((g) => {
      const items = g.keys
        .filter((k) => !primaryKeys.has(k))
        .map((k) => ITEM_BY_KEY[k])
        .filter((it) => it && hasMenu(access, it.ident));
      return { label: g.label, items };
    }).filter((g) => g.items.length > 0);
  }, [access, tabs]);

  const moreActive = useMemo(() => {
    const primaryKeys = new Set(tabs.map((t) => t.key));
    return !primaryKeys.has(page as PageKey) && page !== 'profil';
  }, [page, tabs]);

  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('mousedown', onDoc);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDoc);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  // Tutup menu saat pindah halaman.
  useEffect(() => { setOpen(false); }, [page]);

  const go = (p: PageKey) => {
    onNavigate(p);
    setOpen(false);
  };

  return (
    <div className="mobile-bottom-nav" ref={wrapRef} aria-label="Navigasi utama mobile">
      {tabs.map((t) => {
        const active = page === t.key;
        return (
          <button
            key={t.key}
            type="button"
            className={`mobile-bottom-nav-item${active ? ' active' : ''}`}
            onClick={() => go(t.key)}
            aria-current={active ? 'page' : undefined}
            aria-label={t.label}
          >
            <i className={`bi ${t.icon}`}></i>
            <span>{t.label}</span>
          </button>
        );
      })}

      <div className="dropup flex-fill d-flex" style={{ position: 'relative' }}>
        <button
          type="button"
          className={`mobile-bottom-nav-item${moreActive || open ? ' active' : ''}`}
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          aria-haspopup="menu"
          aria-label="Menu lainnya"
          style={{ width: '100%' }}
        >
          <i className={`bi ${open ? 'bi-grid-fill' : 'bi-grid'}`}></i>
          <span>Lainnya</span>
        </button>

        {open && (
          <div
            className="dropdown-menu dropdown-menu-end show mobile-more-menu"
            role="menu"
            style={{
              position: 'absolute',
              right: 8,
              bottom: 'calc(100% + 10px)',
              left: 'auto',
              top: 'auto',
              display: 'block',
              maxHeight: 'min(68vh, 560px)',
              overflowY: 'auto',
            }}
          >
            {moreGroups.map((g) => (
              <div className="mobile-more-section" key={g.label}>
                <div className="mobile-more-section-title">{g.label}</div>
                <div className="mobile-more-grid">
                  {g.items.map((it) => (
                    <button
                      key={it.key}
                      type="button"
                      role="menuitem"
                      className={`mobile-more-item${page === it.key ? ' active' : ''}`}
                      onClick={() => go(it.key)}
                      style={{ border: 'none', background: 'transparent', width: '100%', textAlign: 'left' }}
                    >
                      <i className={`bi ${it.icon}`}></i>
                      <span>{it.label}</span>
                    </button>
                  ))}
                </div>
              </div>
            ))}
            <div className="mobile-more-section">
              <div className="mobile-more-grid">
                <button
                  type="button"
                  role="menuitem"
                  className={`mobile-more-item${page === 'profil' ? ' active' : ''}`}
                  onClick={() => go('profil')}
                  style={{ border: 'none', background: 'transparent', width: '100%', textAlign: 'left' }}
                >
                  <i className="bi bi-person-circle"></i>
                  <span>Profil</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  className="mobile-more-item mobile-more-logout"
                  onClick={() => { setOpen(false); onLogout(); }}
                  style={{ border: 'none', background: 'transparent', width: '100%', textAlign: 'left' }}
                >
                  <i className="bi bi-box-arrow-right"></i>
                  <span>Keluar</span>
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
