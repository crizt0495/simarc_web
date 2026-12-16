/**
 * Pagination — komponen navigasi halaman tunggal untuk seluruh modul.
 *
 * Menyediakan:
 * - Informasi rentang data yang konsisten (Menampilkan a–b dari c).
 * - Tombol pertama / sebelumnya / halaman / berikutnya / terakhir.
 * - Jendela nomor halaman (maks. ±2 halaman) agar tidak meledak pada data besar.
 * - Target sentuh yang nyaman dan tombol tepi yang disembunyikan di layar kecil.
 * - Reset otomatis ke halaman 1 ketika `resetKey` berubah (filter/pencarian).
 */
import React, { useEffect, useMemo, useRef } from 'react';

const nf = new Intl.NumberFormat('id-ID');

export const ITEMS_PER_PAGE = 10;

/** Daftar halaman yang ditampilkan: angka atau '…' sebagai pemisah. */
export function paginationWindow(current: number, total: number): Array<number | '…'> {
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1);

  const HALF = 2;
  let start = Math.max(2, current - HALF);
  let end = Math.min(total - 1, current + HALF);
  if (current <= 4) { start = 2; end = 5; }
  else if (current >= total - 3) { start = total - 4; end = total - 1; }

  const out: Array<number | '…'> = [1];
  if (start > 2) out.push('…');
  for (let p = start; p <= end; p++) out.push(p);
  if (end < total - 1) out.push('…');
  out.push(total);
  return out;
}

export interface PaginationProps {
  /** Halaman aktif (1-based). Nilai di luar rentang akan diklem. */
  page: number;
  totalPages: number;
  /** Jumlah seluruh data setelah filter. */
  totalItems: number;
  perPage?: number;
  /** Kata yang mengikuti jumlah data, mis. "arsip", "role", "izin". */
  label: string;
  onChange: (page: number) => void;
  /** Konten tambahan di sisi keterangan (mis. status error / jumlah terpilih). */
  info?: React.ReactNode;
  /** Ubah nilai ini untuk kembali ke halaman 1 (filter/pencarian berubah). */
  resetKey?: string | number;
  /** 'card' = footer kartu; 'plain' = footer tanpa latar kartu. */
  variant?: 'card' | 'plain';
}

export const Pagination: React.FC<PaginationProps> = ({
  page,
  totalPages,
  totalItems,
  perPage = ITEMS_PER_PAGE,
  label,
  onChange,
  info,
  resetKey,
  variant = 'card',
}) => {
  const count = Math.max(1, Math.floor(totalPages));
  const current = Math.min(Math.max(1, page), count);
  const pages = useMemo(() => paginationWindow(current, count), [current, count]);

  const from = totalItems === 0 ? 0 : (current - 1) * perPage + 1;
  const to = Math.min(current * perPage, totalItems);

  const changeRef = useRef(onChange);
  useEffect(() => { changeRef.current = onChange; }, [onChange]);

  // Jika data menyusut, sinkronkan state halaman induk supaya tidak "nyangkut".
  useEffect(() => {
    if (page > count) changeRef.current(count);
    else if (page < 1) changeRef.current(1);
  }, [page, count]);

  // Filter/pencarian berubah → kembali ke halaman pertama.
  const firstRender = useRef(true);
  useEffect(() => {
    if (firstRender.current) { firstRender.current = false; return; }
    changeRef.current(1);
  }, [resetKey]);

  const go = (p: number) => changeRef.current(Math.min(Math.max(1, p), count));
  const itemClass = (p: number) => `page-item${p === current ? ' active' : ''}`;

  return (
    <div
      className={`app-pagination d-flex justify-content-between align-items-center px-3 py-2 border-top flex-wrap gap-2 mt-2${variant === 'card' ? ' app-pagination-card' : ''}`}
    >
      <small className="text-muted fw-600">
        Menampilkan <strong>{nf.format(from)}–{nf.format(to)}</strong> dari <strong>{nf.format(totalItems)}</strong> {label}
        {' · '}Halaman <strong>{current}</strong> dari <strong>{count}</strong>
        {info}
      </small>
      {count > 1 && <nav aria-label="Navigasi halaman">
        <ul className="pagination pagination-sm mb-0">
          <li className={`page-item pagination-edge${current <= 1 ? ' disabled' : ''}`}>
            <button type="button" className="page-link" onClick={() => go(1)} disabled={current <= 1} title="Halaman pertama" aria-label="Halaman pertama">
              <i className="bi bi-chevron-double-left" />
            </button>
          </li>
          <li className={`page-item${current <= 1 ? ' disabled' : ''}`}>
            <button type="button" className="page-link" onClick={() => go(current - 1)} disabled={current <= 1} title="Sebelum" aria-label="Halaman sebelumnya">
              <i className="bi bi-chevron-left" />
            </button>
          </li>
          {pages.map((p, i) => p === '…' ? (
            <li key={`gap-${i}`} className="page-item pagination-gap disabled"><span className="page-link">…</span></li>
          ) : (
            <li key={p} className={itemClass(p)}>
              <button type="button" className="page-link" onClick={() => go(p)} aria-label={`Halaman ${p}`} aria-current={p === current ? 'page' : undefined}>{p}</button>
            </li>
          ))}
          <li className={`page-item${current >= count ? ' disabled' : ''}`}>
            <button type="button" className="page-link" onClick={() => go(current + 1)} disabled={current >= count} title="Berikut" aria-label="Halaman berikutnya">
              <i className="bi bi-chevron-right" />
            </button>
          </li>
          <li className={`page-item pagination-edge${current >= count ? ' disabled' : ''}`}>
            <button type="button" className="page-link" onClick={() => go(count)} disabled={current >= count} title="Halaman terakhir" aria-label="Halaman terakhir">
              <i className="bi bi-chevron-double-right" />
            </button>
          </li>
        </ul>
      </nav>}
    </div>
  );
};

export default Pagination;
