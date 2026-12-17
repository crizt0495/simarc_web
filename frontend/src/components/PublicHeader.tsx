/**
 * PublicHeader — header landing page publik: judul di kiri, tombol masuk
 * di pojok kanan atas. Dipakai di landing page pencarian publik.
 */
import React from 'react';
import { WindowControls } from './WindowControls';
import { isDesktopApp } from '../lib/bindings';

export interface PublicHeaderProps {
  onLogin: () => void;
  sessionName?: string | null;
  onEnterDashboard?: () => void;
  /** Menutup aplikasi desktop (opsional). */
  onExit?: () => void;
}

export const PublicHeader: React.FC<PublicHeaderProps> = ({
  onLogin,
  sessionName,
  onEnterDashboard,
  onExit,
}) => (
  <div className="card-header public-brand-header d-flex align-items-center justify-content-between flex-wrap gap-3">
    <div className="d-flex align-items-center gap-3">
      <span className="public-brand-mark">
        <i className="bi bi-archive-fill fs-5"></i>
      </span>
      <div className="brand-lockup">
        <div className="public-brand-name">SIMARC</div>
        <div className="public-brand-tag">Sistem Informasi Manajemen Arsip Record Center</div>
      </div>
    </div>

    <div className="d-flex align-items-center gap-2 flex-wrap">
      {sessionName ? (
        <div className="d-flex align-items-center gap-2">
          <span className="d-flex flex-column text-end lh-sm">
            <span className="small fw-semibold text-dark">{sessionName}</span>
            <span className="text-muted" style={{ fontSize: '.72rem' }}>Sesi aktif</span>
          </span>
          <button
            type="button"
            className="btn btn-primary btn-sm rounded-pill px-3 fw-700"
            onClick={onEnterDashboard}
            title="Masuk ke Dashboard"
          >
            <i className="bi bi-speedometer2 me-1"></i>Dashboard
          </button>
        </div>
      ) : (
        <button
          type="button"
          className="btn btn-primary btn-sm rounded-pill px-3 fw-700"
          onClick={onLogin}
          title="Masuk sebagai petugas"
        >
          <i className="bi bi-box-arrow-in-right me-1"></i>Login Petugas
        </button>
      )}
      {onExit && isDesktopApp() && (
        <button
          type="button"
          className="btn btn-outline-danger btn-sm rounded-pill px-3"
          onClick={onExit}
          title="Tutup aplikasi"
        >
          <i className="bi bi-power me-1"></i>Keluar
        </button>
      )}
      <WindowControls />
    </div>
  </div>
);

export default PublicHeader;
