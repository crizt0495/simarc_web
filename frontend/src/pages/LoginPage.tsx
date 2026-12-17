/**
 * LoginPage — halaman login petugas SIMARC.
 */
import React, { useState } from 'react';
import { login, type Profile } from '../lib/bindings';
import { WindowControls } from '../components/WindowControls';

export interface LoginPageProps {
  onSuccess: (profile: Profile) => void;
  onBack: () => void;
}

export const LoginPage: React.FC<LoginPageProps> = ({ onSuccess, onBack }) => {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const profile = await login(username.trim(), password);
      onSuccess(profile);
    } catch (err) {
      const raw = String(err);
      setError(
        raw.includes('tidak ditemukan') ? 'Username tidak ditemukan.'
          : raw.includes('password salah') ? 'Password yang Anda masukkan salah.'
          : 'Gagal masuk. Periksa koneksi atau coba lagi.'
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="login-page">
      <WindowControls floating />
      <div className="login-shell">
        <div className="login-hero">
          <div className="login-hero-inner">
            <div className="login-hero-badge"><i className="bi bi-shield-lock"></i>Akses Petugas SIMARC</div>
            <h1 className="login-hero-title">Kelola arsip lebih tertata dan terpercaya.</h1>
            <p className="login-hero-sub">
              Masuk ke sistem untuk mengelola data arsip, peminjaman, retensi, dan layanan record center dalam satu tempat.
            </p>
            <ul className="login-feature-list">
              <li>
                <span className="login-feature-icon"><i className="bi bi-search"></i></span>
                <span>Pencarian arsip cepat berdasarkan nomor, uraian, unit, dan lokasi.</span>
              </li>
              <li>
                <span className="login-feature-icon"><i className="bi bi-folder-check"></i></span>
                <span>Pengelolaan berkas digital dan fisik yang rapi serta mudah ditelusuri.</span>
              </li>
              <li>
                <span className="login-feature-icon"><i className="bi bi-shield-check"></i></span>
                <span>Akses aman untuk petugas dengan kontrol peran dan hak akses.</span>
              </li>
            </ul>
          </div>
          <div className="login-hero-foot">
            <i className="bi bi-archive me-2"></i>SIMARC — Sistem Informasi Manajemen Arsip Record Center
          </div>
        </div>

        <div className="login-panel">
          <div className="login-panel-brand"><i className="bi bi-archive-fill"></i></div>
          <div className="login-panel-title">Selamat datang</div>
          <div className="login-panel-sub">Masuk menggunakan akun petugas untuk melanjutkan ke dashboard SIMARC.</div>

          {error && (
            <div className="alert alert-danger d-flex align-items-start gap-2 py-2 px-3 mb-3" role="alert" style={{ fontSize: '.82rem' }}>
              <i className="bi bi-exclamation-triangle-fill mt-1"></i>
              <div className="flex-grow-1">{error}</div>
              <button type="button" className="btn-close btn-sm" aria-label="Tutup" onClick={() => setError(null)}></button>
            </div>
          )}

          <form onSubmit={submit} autoComplete="off">
            <div className="mb-3">
              <label className="form-label">Username</label>
              <div className="input-group">
                <span className="input-group-text"><i className="bi bi-person"></i></span>
                <input
                  type="text"
                  className="form-control"
                  placeholder="Masukkan username"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  autoFocus
                  required
                />
              </div>
            </div>

            <div className="mb-3">
              <label className="form-label">Password</label>
              <div className="input-group">
                <span className="input-group-text"><i className="bi bi-lock"></i></span>
                <input
                  type={showPassword ? 'text' : 'password'}
                  className="form-control"
                  placeholder="Masukkan password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
                <button
                  type="button"
                  className="btn btn-outline-secondary"
                  onClick={() => setShowPassword((v) => !v)}
                  tabIndex={-1}
                  aria-label={showPassword ? 'Sembunyikan password' : 'Tampilkan password'}
                  title={showPassword ? 'Sembunyikan password' : 'Tampilkan password'}
                >
                  <i className={`bi ${showPassword ? 'bi-eye-slash' : 'bi-eye'}`}></i>
                </button>
              </div>
            </div>

            <div className="d-flex justify-content-between align-items-center gap-2 mb-4 flex-wrap">
              <span className="small text-muted"><i className="bi bi-info-circle me-1"></i>Gunakan akun petugas yang terdaftar.</span>
            </div>

            <button type="submit" className="btn btn-primary w-100 rounded-pill login-submit" disabled={busy}>
              {busy
                ? <><span className="spinner-border spinner-border-sm me-2"></span>Memeriksa akun…</>
                : <><i className="bi bi-box-arrow-in-right me-2"></i>Masuk ke SIMARC</>}
            </button>
          </form>

          <div className="text-center mt-4">
            <button type="button" className="btn btn-link login-back-link text-decoration-none" onClick={onBack}>
              <i className="bi bi-arrow-left me-1"></i>Kembali ke pencarian publik
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};

export default LoginPage;
