/**
 * PublicSearchPage — landing page untuk viewer (tanpa login) yang mencari arsip.
 *
 * - Tidak membutuhkan login & AppShell (sidebar/topbar).
 * - Full filter: status, pemberkasan, kode klasifikasi, jenis arsip,
 *   unit kerja, tanggal range, keyword (nomor/nama/uraian/unit).
 * - Hasil ditampilkan dalam tabel kaya + pagination + action cart.
 */
import React, { useEffect, useMemo, useState } from 'react';
import { getMasterOptions, listArsipDetail, quitApp, openArsipDigital } from '../lib/bindings';
import PublicHeader from '../components/PublicHeader';
import { ArsipDetailModal } from '../components/ArsipDetailModal';
import SearchableSelect from '../components/SearchableSelect';
import Pagination from '../components/Pagination';

/* ── warna badge status arsip ── */
const statusBadge = (s: unknown): string => {
  const v = String(s ?? '').toLowerCase();
  if (v === 'aktif' || v === 'diberkaskan') return 'bg-success-subtle text-success-emphasis border border-success-subtle';
  if (v === 'inaktif') return 'bg-secondary-subtle text-secondary-emphasis border border-secondary-subtle';
  if (v === 'siap_penyusutan') return 'bg-warning-subtle text-warning-emphasis border border-warning-subtle';
  if (v === 'musnah') return 'bg-danger-subtle text-danger-emphasis border border-danger-subtle';
  return 'bg-info-subtle text-info-emphasis border border-info-subtle';
};

export interface PublicSearchPageProps {
  onLogin?: () => void;
  sessionName?: string | null;
}

export const PublicSearchPage: React.FC<PublicSearchPageProps> = ({ onLogin, sessionName }) => {
  const [rows, setRows] = useState<any[]>([]);
  const [opts, setOpts] = useState<Record<string, any[]>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [detail, setDetail] = useState<any | null>(null);

  /* ── draft filter (user input) ── */
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [applied, setApplied] = useState<Record<string, string>>({});
  const [page, setPage] = useState(1);
  const perPage = 10;

  /* ── load data (bawa semua arsip) dengan retry sampai DB backend siap ── */
  useEffect(() => {
    let cancelled = false;
    let attempt = 0;
    const maxAttempts = 12;

    const load = async () => {
      attempt += 1;
      setLoading(true);
      try {
        const [r, o] = await Promise.all([listArsipDetail(), getMasterOptions()]);
        if (cancelled) return;
        setRows(Array.isArray(r) ? r : []);
        setOpts(o || {});
        setError(null);

        // Jika DB belum siap, r kosong — jadwalkan retry (kecuali percobaan terakhir).
        if ((!Array.isArray(r) || r.length === 0) && attempt < maxAttempts) {
          setTimeout(load, Math.min(300 * attempt, 1500));
          return;
        }
        setLoading(false);
      } catch (e) {
        if (cancelled) return;
        setError(String(e));
        if (attempt < maxAttempts) {
          setTimeout(load, Math.min(300 * attempt, 1500));
        } else {
          setLoading(false);
        }
      }
    };

    void load();
    return () => { cancelled = true; };
  }, []);

  const handleOpenDigital = async (id: string) => {
    try {
      await openArsipDigital(id);
    } catch (e) {
      console.error(e);
    }
  };

  /* ── filter klien (dataset data penuh, filter lokal) ──
     Semua kunci draft dipakai langsung (camelCase) — kunci identik dengan
     field map dari backend: nomor/nama/uraian/status/unitId/…
     Filter teks diterapkan per-field DAN keyword serba bisa. */
  const normStatus = (s: unknown) => String(s ?? '').toLowerCase().replace(/\s+/g, '_');

  const filtered = useMemo(() => {
    const q = (applied.q || '').trim().toLowerCase();
    let out = rows;

    if (q) {
      out = out.filter((a) =>
        [a.nomor, a.nama, a.uraian, a.unit, a.kodeKlasifikasiTxt, a.lokasi, a.jenisName, a.status].some(
          (f: string) => (f || '').toLowerCase().includes(q)));
    }
    if (applied.nomor) out = out.filter((a) => (a.nomor || '').toLowerCase().includes(applied.nomor.toLowerCase()));
    if (applied.nama) out = out.filter((a) => (a.nama || '').toLowerCase().includes(applied.nama.toLowerCase()));
    if (applied.uraian) out = out.filter((a) => (a.uraian || '').toLowerCase().includes(applied.uraian.toLowerCase()));
    // Bandingkan status tanpa memandang besar-kecil huruf/underscore.
    if (applied.status) out = out.filter((a) => normStatus(a.status) === normStatus(applied.status));
    if (applied.pemberkasanId) out = out.filter((a) => String(a.pemberkasanId || '') === applied.pemberkasanId);
    if (applied.kodeKlasifikasiId) out = out.filter((a) => String(a.kodeKlasifikasiId || '') === applied.kodeKlasifikasiId);
    if (applied.jenisArsipId) out = out.filter((a) => String(a.jenisArsipId || '') === applied.jenisArsipId);
    if (applied.lokasiArsipId) out = out.filter((a) => String(a.lokasiArsipId || '') === applied.lokasiArsipId);
    if (applied.unitKerjaId) out = out.filter((a) => String(a.unitId || '') === applied.unitKerjaId);
    if (applied.berkasDigital === 'sudah_ada') out = out.filter((a) => a.berkas);
    if (applied.berkasDigital === 'belum_ada') out = out.filter((a) => !a.berkas);
    if (applied.startDate) out = out.filter((a) => String(a.tanggal || '') >= applied.startDate);
    if (applied.endDate) out = out.filter((a) => String(a.tanggal || '') <= applied.endDate);
    return out;
  }, [rows, applied]);

  const totalPages = Math.max(1, Math.ceil(filtered.length / perPage));
  const curPage = Math.min(page, totalPages);
  const pageRows = filtered.slice((curPage - 1) * perPage, curPage * perPage);

  const activeFilterCount = Object.values(applied).filter((v) => v && v !== '').length;

  const applyFilter = (e: React.FormEvent) => {
    e.preventDefault();
    // Kunci draft = kunci field backend (camelCase) — salin langsung.
    const next: Record<string, string> = {};
    Object.entries(draft).forEach(([k, v]) => { if (v) next[k] = v; });
    setApplied(next);
    setPage(1);
  };

  const clearFilter = () => {
    setDraft({});
    setApplied({});
    setPage(1);
  };

  /* ── tombol keluar: tutup aplikasi desktop ── */
  const doExit = async () => {
    if (!window.confirm('Keluar dari aplikasi SIMARC?')) return;
    try {
      await quitApp();
    } catch {
      window.close();
    }
  };

  const totalArsip = rows.length;
  const digitalCount = rows.filter((a) => a.berkas).length;
  const unitCount = new Set(rows.map((a) => a.unit).filter(Boolean)).size;
  const quickTerms = ['SPJ', 'Kontrak', 'Keuangan', 'Surat Keputusan', 'Laporan'];

  const runQuickSearch = (term: string) => {
    const next = { ...draft, q: term };
    setDraft(next);
    setApplied({ q: term });
    setPage(1);
  };

  return (
    <>
    <div className="public-landing">
      <div className="container-fluid py-3 py-xl-4 public-shell">

        <div className="public-hero mb-3 mb-xl-4">
          <div className="public-hero-bg" aria-hidden="true">
            <span className="public-orb public-orb-a" />
            <span className="public-orb public-orb-b" />
            <span className="public-grid-lines" />
          </div>
          <div className="public-hero-inner">
            <div className="row g-4 align-items-center">
              <div className="col-lg-7">
                <div className="public-hero-eyebrow"><i className="bi bi-stars"></i>Portal Resmi Record Center</div>
                <h1 className="public-hero-title">Arsip tertata.<br /><span className="public-hero-title-accent">Informasi mudah ditemukan.</span></h1>
                <p className="public-hero-sub">Telusuri koleksi arsip Record Center secara cepat berdasarkan nomor, nama, uraian, unit kerja, lokasi, hingga ketersediaan berkas digital.</p>

                <div className="public-hero-actions d-flex gap-2 flex-wrap mt-4">
                  <a className="btn btn-light rounded-pill px-4 fw-800" href="#pencarian-arsip">
                    <i className="bi bi-search me-2"></i>Mulai Cari Arsip
                  </a>
                  {sessionName ? (
                    <button type="button" className="btn btn-outline-light rounded-pill px-4 fw-700" onClick={onLogin}>
                      <i className="bi bi-speedometer2 me-2"></i>Buka Dashboard
                    </button>
                  ) : (
                    <button type="button" className="btn btn-outline-light rounded-pill px-4 fw-700" onClick={() => onLogin?.()}>
                      <i className="bi bi-box-arrow-in-right me-2"></i>Login Petugas
                    </button>
                  )}
                </div>

                <div className="public-quick mt-4">
                  <span className="public-quick-label">Pencarian cepat:</span>
                  {quickTerms.map((term) => (
                    <button key={term} type="button" className="public-quick-chip" onClick={() => runQuickSearch(term)}>
                      <i className="bi bi-lightning-charge-fill me-1"></i>{term}
                    </button>
                  ))}
                </div>
              </div>

              <div className="col-lg-5">
                <div className="public-hero-panel">
                  <div className="public-hero-panel-head">
                    <div>
                      <div className="public-hero-panel-title">Ringkasan Arsip</div>
                      <div className="public-hero-panel-sub">Data publik yang dapat ditelusuri</div>
                    </div>
                    <span className="public-live-pill"><span className="public-live-dot" />Live</span>
                  </div>
                  <div className="row g-2 g-md-3">
                    <div className="col-6">
                      <div className="public-stat">
                        <div className="public-stat-icon"><i className="bi bi-archive"></i></div>
                        <div className="public-stat-value">{totalArsip.toLocaleString('id-ID')}</div>
                        <div className="public-stat-label">Total Arsip</div>
                      </div>
                    </div>
                    <div className="col-6">
                      <div className="public-stat">
                        <div className="public-stat-icon"><i className="bi bi-file-earmark-check"></i></div>
                        <div className="public-stat-value">{digitalCount.toLocaleString('id-ID')}</div>
                        <div className="public-stat-label">Berkas Digital</div>
                      </div>
                    </div>
                    <div className="col-6">
                      <div className="public-stat">
                        <div className="public-stat-icon"><i className="bi bi-building"></i></div>
                        <div className="public-stat-value">{unitCount.toLocaleString('id-ID')}</div>
                        <div className="public-stat-label">Unit Kerja</div>
                      </div>
                    </div>
                    <div className="col-6">
                      <div className="public-stat">
                        <div className="public-stat-icon"><i className="bi bi-shield-check"></i></div>
                        <div className="public-stat-value">Aman</div>
                        <div className="public-stat-label">Tertata & Terlacak</div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div className="card public-search-card" id="pencarian-arsip">
          <PublicHeader
            onLogin={() => onLogin?.()}
            sessionName={sessionName ?? null}
            onEnterDashboard={onLogin}
            onExit={() => void doExit()}
          />

        <form onSubmit={applyFilter} className="public-filter-panel">
          <div className="d-flex justify-content-between align-items-start gap-2 flex-wrap">
            <div>
              <div className="public-filter-title"><i className="bi bi-funnel-fill text-primary me-2"></i>Pencarian Arsip</div>
              <div className="public-filter-sub">Gunakan kata kunci atau filter untuk mempersempit hasil pencarian.</div>
            </div>
            {activeFilterCount > 0 && (
              <span className="badge bg-primary-subtle text-primary-emphasis border border-primary-subtle rounded-pill px-3 py-2">{activeFilterCount} filter aktif</span>
            )}
          </div>

          <div className="row g-3">
            <div className="col-12 col-lg-7">
              <label className="form-label small fw-700 mb-1">Kata Kunci</label>
              <div className="input-group public-search-input">
                <span className="input-group-text"><i className="bi bi-search"></i></span>
                <input type="text" className="form-control" placeholder="Cari nomor, nama, uraian, lokasi, unit, atau status…"
                       value={draft.q ?? ''} onChange={(e) => setDraft({ ...draft, q: e.target.value })} autoComplete="off" />
              </div>
            </div>
            <div className="col-12 col-md-6 col-lg-3">
              <label className="form-label small fw-700 mb-1">Lokasi Arsip</label>
              <SearchableSelect
                options={(opts.lokasiArsip ?? []).map((o: any) => ({ value: o.id, label: o.name }))}
                value={draft.lokasiArsipId ?? ''}
                onChange={(v) => setDraft({ ...draft, lokasiArsipId: v })}
                placeholder="Semua Lokasi"
              />
            </div>
            <div className="col-12 col-md-6 col-lg-2">
              <label className="form-label small fw-700 mb-1">Berkas Digital</label>
              <SearchableSelect
                options={[
                  { value: '', label: 'Semua' },
                  { value: 'sudah_ada', label: 'Sudah Ada' },
                  { value: 'belum_ada', label: 'Belum Ada' },
                ]}
                value={draft.berkasDigital ?? ''}
                onChange={(v) => setDraft({ ...draft, berkasDigital: v })}
                placeholder="Semua"
              />
            </div>

            <div className="col-12 col-md-6 col-lg-3">
              <label className="form-label small fw-700 mb-1">Tanggal Awal</label>
              <input type="date" className="form-control"
                     value={draft.startDate ?? ''} onChange={(e) => setDraft({ ...draft, startDate: e.target.value })} />
            </div>
            <div className="col-12 col-md-6 col-lg-3">
              <label className="form-label small fw-700 mb-1">Tanggal Akhir</label>
              <input type="date" className="form-control"
                     value={draft.endDate ?? ''} onChange={(e) => setDraft({ ...draft, endDate: e.target.value })} />
            </div>
            <div className="col-12 col-lg-6 d-flex align-items-end gap-2 flex-wrap">
              <button type="submit" className="btn btn-primary rounded-pill px-4 fw-700">
                <i className="bi bi-search me-2"></i>Cari Arsip
              </button>
              <button type="button" className="btn btn-outline-secondary rounded-pill px-4 fw-700" onClick={clearFilter}>
                <i className="bi bi-arrow-counterclockwise me-2"></i>Reset
              </button>
              {activeFilterCount > 0 && <span className="small text-muted fw-600">Menampilkan hasil dengan filter terpilih.</span>}
            </div>
          </div>
        </form>

        <div className="public-results-head d-flex justify-content-between align-items-center gap-2 flex-wrap">
          <div>
            <h2 className="public-results-title"><i className="bi bi-table text-primary me-2"></i>Daftar Arsip Record Center</h2>
            <div className="public-results-meta">Telusuri dan buka detail arsip yang Anda butuhkan.</div>
          </div>
          <span className="badge bg-light text-secondary border rounded-pill px-3 py-2 fw-700">
            {filtered.length.toLocaleString('id-ID')} hasil
          </span>
        </div>

        {/* RESULTS */}
        {loading ? (
          <div className="card-body text-center py-5">
            <div className="spinner-border text-primary" role="status" aria-label="Loading..."></div>
            <div className="text-muted small mt-2">Memuat daftar arsip…</div>
          </div>
        ) : error ? (
          <div className="card-body text-center py-5">
            <i className="bi bi-exclamation-triangle-fill text-danger fs-3 d-block mb-2"></i>
            <h6 className="text-danger mb-1">Gagal memuat data</h6>
            <p className="text-muted small mb-0">{error}</p>
          </div>
        ) : filtered.length === 0 ? (
          <div className="card-body text-center py-5">
            <i className="bi bi-inbox fs-2 d-block mb-2 text-muted"></i>
            <p className="text-muted mb-0">Tidak ditemukan hasil sesuai kriteria</p>
          </div>
        ) : (
          <>
            <div className="table-responsive">
              <table className="table table-hover table-striped table-sm align-middle mb-0" style={{ tableLayout: 'fixed', minWidth: 1100, width: '100%' }}>
                <thead className="table-light sticky-top">
                  <tr>
                    <th style={{ width: 140 }}>Nomor</th>
                    <th>Nama Arsip</th>
                    <th style={{ width: 180 }}>Uraian</th>
                    <th style={{ width: 140 }}>Unit Kerja</th>
                    <th style={{ width: 150 }}>Lokasi Arsip</th>
                    <th style={{ width: 110 }}>Jenis</th>
                    <th className="text-center" style={{ width: 92 }}>Tanggal</th>
                    <th className="text-center" style={{ width: 60 }}>Berkas</th>
                    <th className="text-center" style={{ width: 100 }}>Status</th>
                    <th className="text-center" style={{ width: 84 }}>Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {pageRows.map((ar) => (
                    <tr key={ar.id}>
                      <td className="fw-semibold small" style={{ wordBreak: 'break-word' }}>{ar.nomor || '—'}</td>
                      <td className="small" style={{ wordBreak: 'break-word' }}>{ar.nama || '—'}</td>
                      <td className="small" style={{ wordBreak: 'break-word', whiteSpace: 'normal' }}>{ar.uraian || '—'}</td>
                      <td className="small" style={{ wordBreak: 'break-word' }}>{ar.unit || '—'}</td>
                      <td className="small" style={{ wordBreak: 'break-word' }}>{ar.lokasi || '—'}</td>
                      <td className="small" style={{ wordBreak: 'break-word' }}>{ar.jenisName || '—'}</td>
                      <td className="text-center small text-muted">{ar.tanggal || '—'}</td>
                      <td className="text-center">
                        {ar.berkas
                          ? <i className="bi bi-file-earmark-check text-success" title="Berkas tersedia"></i>
                          : <i className="bi bi-file-earmark-x text-warning" title="Tidak ada berkas"></i>}
                      </td>
                      <td className="text-center">
                        <span className={`badge ${statusBadge(ar.status)}`}>{ar.status ? ar.status.replace(/_/g, ' ') : '—'}</span>
                      </td>
                      <td className="text-center">
                        {ar.berkas && (
                          <button type="button" className="btn btn-sm btn-outline-success rounded-pill px-2 me-1" onClick={() => void handleOpenDigital(ar.id)} title="Buka berkas digital">
                            <i className="bi bi-file-earmark-check"></i></button>
                        )}
                        <button type="button" className="btn btn-sm btn-outline-primary rounded-pill px-2" onClick={() => setDetail(ar)} title="Lihat detail">
                          <i className="bi bi-eye "></i></button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {/* PAGINATION */}
            <Pagination
              page={page}
              totalPages={totalPages}
              totalItems={filtered.length}
              perPage={perPage}
              label="hasil"
              onChange={setPage}
              info={activeFilterCount > 0 ? <span className="ms-2 badge bg-danger">{activeFilterCount} filter aktif</span> : <span className="ms-2">(total {rows.length})</span>}
            />
          </>
        )}
        </div>

        <div className="public-footer-note">
          <span><i className="bi bi-archive me-2"></i>SIMARC — Sistem Informasi Manajemen Arsip Record Center</span>
          <span className="text-muted">Melayani penelusuran arsip dengan cepat dan tertib.</span>
        </div>
      </div>
    </div>
    <ArsipDetailModal detail={detail} onClose={() => setDetail(null)} onOpenDigital={handleOpenDigital} />
  </>
  );
};

export default PublicSearchPage;
