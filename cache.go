package main

import (
	"sync"
	"time"
)

// Cache baca in-memory untuk data master yang mahal diambil dari TiDB Cloud.
//
// Tanpa cache, setiap navigasi halaman memanggil ListArsipDetail (≈4.200 arsip
// + relasi) dan/atau GetMasterOptions (≈3.900 kode klasifikasi) — masing-masing
// 2–8 detik karena latensi cloud. Dengan cache, panggilan berikutnya instan.
//
// Cache diinvalidasi otomatis pada setiap operasi tulis (writeActivity dan
// seluruh Save*/Delete*), sehingga data yang ditampilkan selalu segar.
//
// Cache disimpan di level paket (bukan per-App) karena versi web membuat satu
// App per permintaan HTTP. Instance server yang sama tetap berbagi cache, dan
// invalidasi dari satu permintaan langsung terlihat oleh permintaan lain.
const masterCacheTTL = 10 * time.Minute
const authCacheTTL = 2 * time.Minute

var masterCache = struct {
	mu      sync.RWMutex
	arsip   []map[string]interface{}
	arsipAt time.Time
	opts    map[string][]map[string]interface{}
	optsAt  time.Time

	dashStats   map[string]interface{}
	dashStatsAt time.Time
	dashExtra   map[string]interface{}
	dashExtraAt time.Time

	permMu sync.RWMutex
	perms  map[string]permCacheEntry
}{}

type permCacheEntry struct {
	v  map[string]interface{}
	at time.Time
}

// Kunci pemuatan dipakai untuk menggabungkan permintaan yang datang
// bersamaan. Saat aplikasi dibuka, warm-up startup dan halaman pertama bisa
// meminta data yang sama tepat pada waktu yang sama. Tanpa kunci ini query
// berat ke TiDB Cloud dijalankan dua kali dan justru memperlambat keduanya.
var arsipLoadMu sync.Mutex
var optsLoadMu sync.Mutex
var dashStatsMu sync.Mutex
var dashExtraMu sync.Mutex

// getArsipCache mengembalikan salinan cache arsip bila masih segar.
func (a *App) getArsipCache() ([]map[string]interface{}, bool) {
	masterCache.mu.RLock()
	defer masterCache.mu.RUnlock()
	if len(masterCache.arsip) == 0 || time.Since(masterCache.arsipAt) > masterCacheTTL {
		return nil, false
	}
	return masterCache.arsip, true
}

// setArsipCache menyimpan hasil ListArsipDetail. Hasil kosong tidak di-cache
// agar database yang belum siap tidak "terkunci" kosong.
func (a *App) setArsipCache(rows []map[string]interface{}) {
	if len(rows) == 0 {
		return
	}
	masterCache.mu.Lock()
	masterCache.arsip = rows
	masterCache.arsipAt = time.Now()
	masterCache.mu.Unlock()
}

// getOptsCache mengembalikan cache opsi master bila masih segar.
func (a *App) getOptsCache() (map[string][]map[string]interface{}, bool) {
	masterCache.mu.RLock()
	defer masterCache.mu.RUnlock()
	if len(masterCache.opts) == 0 || time.Since(masterCache.optsAt) > masterCacheTTL {
		return nil, false
	}
	return masterCache.opts, true
}

// setOptsCache menyimpan hasil GetMasterOptions.
func (a *App) setOptsCache(opts map[string][]map[string]interface{}) {
	if len(opts) == 0 {
		return
	}
	masterCache.mu.Lock()
	masterCache.opts = opts
	masterCache.optsAt = time.Now()
	masterCache.mu.Unlock()
}

func (a *App) getDashStatsCache() (map[string]interface{}, bool) {
	masterCache.mu.RLock()
	defer masterCache.mu.RUnlock()
	if len(masterCache.dashStats) == 0 || time.Since(masterCache.dashStatsAt) > masterCacheTTL {
		return nil, false
	}
	return masterCache.dashStats, true
}

func (a *App) setDashStatsCache(v map[string]interface{}) {
	if len(v) == 0 {
		return
	}
	// Jangan cache respons error agar pemulihan otomatis setelah DB siap.
	if _, err := v["error"]; err {
		return
	}
	masterCache.mu.Lock()
	masterCache.dashStats = v
	masterCache.dashStatsAt = time.Now()
	masterCache.mu.Unlock()
}

func (a *App) getDashExtraCache() (map[string]interface{}, bool) {
	masterCache.mu.RLock()
	defer masterCache.mu.RUnlock()
	if len(masterCache.dashExtra) == 0 || time.Since(masterCache.dashExtraAt) > masterCacheTTL {
		return nil, false
	}
	return masterCache.dashExtra, true
}

func (a *App) setDashExtraCache(v map[string]interface{}) {
	if len(v) == 0 {
		return
	}
	if _, err := v["error"]; err {
		return
	}
	masterCache.mu.Lock()
	masterCache.dashExtra = v
	masterCache.dashExtraAt = time.Now()
	masterCache.mu.Unlock()
}

func (a *App) getPermCache(userID string) (map[string]interface{}, bool) {
	masterCache.permMu.RLock()
	e, ok := masterCache.perms[userID]
	masterCache.permMu.RUnlock()
	if !ok || time.Since(e.at) > authCacheTTL {
		return nil, false
	}
	return e.v, true
}

func (a *App) setPermCache(userID string, v map[string]interface{}) {
	if userID == "" || len(v) == 0 {
		return
	}
	masterCache.permMu.Lock()
	if masterCache.perms == nil {
		masterCache.perms = make(map[string]permCacheEntry)
	}
	masterCache.perms[userID] = permCacheEntry{v: v, at: time.Now()}
	masterCache.permMu.Unlock()
}

// invalidateMasterCache membuang seluruh cache baca. Dipanggil setelah ada
// perubahan data agar tampilan langsung mencerminkan kondisi terbaru.
func (a *App) invalidateMasterCache() {
	masterCache.mu.Lock()
	masterCache.arsip = nil
	masterCache.arsipAt = time.Time{}
	masterCache.opts = nil
	masterCache.optsAt = time.Time{}
	masterCache.dashStats = nil
	masterCache.dashStatsAt = time.Time{}
	masterCache.dashExtra = nil
	masterCache.dashExtraAt = time.Time{}
	masterCache.mu.Unlock()

	masterCache.permMu.Lock()
	masterCache.perms = nil
	masterCache.permMu.Unlock()
}
