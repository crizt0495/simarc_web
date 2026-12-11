import React from 'react';
import ReactDOM from 'react-dom/client';
import './styles.css';
import { ThemeProvider } from './lib/theme';
import { ToastProvider } from './lib/toast';
import App from './App';

// Catatan: data contoh (devmock) tidak dipasang di build website. Versi
// website selalu memakai API nyata /api/rpc sehingga tidak ada data palsu
// yang tampil ke pengguna.

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <ThemeProvider>
      <ToastProvider>
        <App />
      </ToastProvider>
    </ThemeProvider>
  </React.StrictMode>,
);
