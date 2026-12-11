package main

// Entrypoint versi website (Vercel). Berkas ini TIDAK dipakai build desktop:
// desktop tetap memakai main.go + Wails. Server ini:
//
//   - menyajikan API JSON /api/rpc yang meneruskan panggilan ke method App,
//   - mengelola sesi login lewat cookie HttpOnly bertanda tangan HMAC,
//   - melayani berkas digital pada /api/digital/{id},
//   - menyajikan bundle SPA dari frontend/dist saat dijalankan lokal.
//
// Database tetap TiDB Cloud (lihat internal/database.Connect). Konfigurasi
// dibaca dari Environment Variables (Vercel) atau .env saat pengembangan.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"arsippro/internal/config"
)

const (
	sessionCookieName = "simarc_session"
	sessionTTL        = 12 * time.Hour
	maxRPCBody        = 32 << 20 // 32 MiB — cukup untuk base64 berkas kecil
)

// bootstrap menyiapkan konfigurasi + database sekali per instance. Panggilan
// berikutnya (permintaan HTTP lain) memakai koneksi yang sama.
var (
	bootstrapOnce sync.Once
	bootstrapApp  *App
)

func ensureBootstrapped() {
	bootstrapOnce.Do(func() {
		app := NewApp()
		app.startup(context.Background())
		bootstrapApp = app
	})
}

func main() {
	log.SetFlags(log.LstdFlags)
	ensureBootstrapped()

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", handleHealth)
	mux.HandleFunc("/api/login", handleLogin)
	mux.HandleFunc("/api/logout", handleLogout)
	mux.HandleFunc("/api/rpc", handleRPC)
	mux.HandleFunc("/api/digital/", handleDigital)
	mux.HandleFunc("/", handleStatic)

	srv := &http.Server{
		Addr:              "0.0.0.0:" + port,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	log.Printf("[simarc-web] mendengarkan pada :%s", port)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("[simarc-web] server berhenti: %v", err)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		next.ServeHTTP(w, r)
	})
}

// ── Sesion ──────────────────────────────────────────────────────────────────

func sessionSecret() []byte {
	for _, key := range []string{os.Getenv("SESSION_KEY"), os.Getenv("SESSION_SECRET")} {
		if v := strings.TrimSpace(key); v != "" {
			return []byte(v)
		}
	}
	// Turunan deterministik dari kredensial database agar seluruh instance
	// serverless memakai kunci yang sama tanpa konfigurasi tambahan.
	seed := "simarc-web|" + config.App.DBHost + "|" + config.App.DBName + "|" + config.App.DBUser + "|" + config.App.DBPass
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

type sessionClaims struct {
	UID string `json:"uid"`
	Exp int64  `json:"exp"`
}

func signSession(uid string) string {
	claims := sessionClaims{UID: uid, Exp: time.Now().Add(sessionTTL).Unix()}
	payload, _ := json.Marshal(claims)
	body := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, sessionSecret())
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func parseSession(token string) (string, bool) {
	token = strings.TrimSpace(token)
	idx := strings.LastIndex(token, ".")
	if idx <= 0 {
		return "", false
	}
	body, sig := token[:idx], token[idx+1:]
	mac := hmac.New(sha256.New, sessionSecret())
	mac.Write([]byte(body))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(sig), []byte(want)) != 1 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", false
	}
	var claims sessionClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return "", false
	}
	if claims.UID == "" || time.Now().Unix() > claims.Exp {
		return "", false
	}
	return claims.UID, true
}

func currentUserID(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	uid, ok := parseSession(c.Value)
	if !ok {
		return ""
	}
	return uid
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, uid string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    signSession(uid),
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return os.Getenv("VERCEL") == "1"
}

// newRequestApp membuat App berumur satu permintaan dengan identitas sesi.
// App menyimpan currentUserID per instance sehingga tidak boleh dipakai
// bersama antar permintaan.
func newRequestApp(r *http.Request) *App {
	app := NewApp()
	app.ctx = r.Context()
	if uid := currentUserID(r); uid != "" {
		app.SetSessionUser(uid)
	}
	return app
}

// ── Handlers ────────────────────────────────────────────────────────────────

func work(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func workError(w http.ResponseWriter, status int, msg string) {
	work(w, status, map[string]interface{}{"error": msg})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	ensureBootstrapped()
	app := newRequestApp(r)
	work(w, http.StatusOK, app.GetStatus())
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		workError(w, http.StatusMethodNotAllowed, "metode tidak diizinkan")
		return
	}
	ensureBootstrapped()
	var in loginRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		workError(w, http.StatusBadRequest, "permintaan login tidak valid")
		return
	}
	app := NewApp()
	app.ctx = r.Context()
	profile, err := app.Login(in.Username, in.Password)
	if err != nil {
		workError(w, http.StatusUnauthorized, err.Error())
		return
	}
	uid, _ := profile["id"].(string)
	if uid == "" {
		workError(w, http.StatusInternalServerError, "sesi login tidak dapat dibuat")
		return
	}
	setSessionCookie(w, r, uid)
	work(w, http.StatusOK, profile)
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		workError(w, http.StatusMethodNotAllowed, "metode tidak diizinkan")
		return
	}
	app := newRequestApp(r)
	app.Logout()
	clearSessionCookie(w, r)
	work(w, http.StatusOK, map[string]interface{}{"ok": true})
}

type rpcRequest struct {
	Method string            `json:"method"`
	Args   []json.RawMessage `json:"args"`
}

type rpcResponse struct {
	Result interface{} `json:"result,omitempty"`
	Error  string      `json:"error,omitempty"`
}

func handleRPC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		workError(w, http.StatusMethodNotAllowed, "metode tidak diizinkan")
		return
	}
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		workError(w, http.StatusUnsupportedMediaType, "Content-Type harus application/json")
		return
	}
	ensureBootstrapped()
	var req rpcRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRPCBody))
	if err := dec.Decode(&req); err != nil {
		workError(w, http.StatusBadRequest, "permintaan tidak valid: "+err.Error())
		return
	}
	req.Method = strings.TrimSpace(req.Method)
	if req.Method == "" {
		workError(w, http.StatusBadRequest, "method wajib diisi")
		return
	}

	app := newRequestApp(r)

	// Pengaturan ditulis ke .env (tidak persisten di hosting). Versi web
	// memakai Environment Variables; tolak dengan pesan yang jelas.
	if req.Method == "SaveSettings" {
		workError(w, http.StatusBadRequest,
			"pengaturan versi web dikelola melalui Environment Variables pada platform hosting")
		return
	}

	result, err := dispatchApp(app, req.Method, req.Args)
	if err != nil {
		workError(w, http.StatusBadRequest, err.Error())
		return
	}
	work(w, http.StatusOK, rpcResponse{Result: result})
}

// webAllowedMethods adalah daftar putih method App yang boleh dipanggil dari
// browser. Method yang membuka dialog OS, menutup proses, atau mengubah .env
// tidak termasuk.
var webAllowedMethods = map[string]bool{
	"AppVersion": true, "AssignArsipToPemberkasan": true, "CanDo": true,
	"ChangePassword": true, "CreateArsipFull": true, "CreateArsip": true,
	"CreateBackupText": true, "CreatePeminjaman": true, "CreatePeminjamanFull": true,
	"CreatePemusnahan": true, "DeleteArsipDigital": true, "DeleteArsip": true,
	"DeleteJadwalRetensi": true, "DeleteJenisArsip": true, "DeleteKodeKlasifikasi": true,
	"DeleteLokasiArsip": true, "DeletePemberkasan": true, "DeletePermission": true,
	"DeleteRole": true, "DeleteUnitKerja": true, "DeleteUser": true,
	"ExportArsipCSVText": true, "ExtractOcrData": true, "FinalizeArsipDigitalUpload": true,
	"GenerateQrDataURL": true, "GetArsipDigitalLink": true, "GetArsipGrowth": true,
	"GetArsipWindowStats": true, "GetBlockchainVerify": true, "GetDashboardExtras": true,
	"GetDashboardStats": true, "GetDBError": true, "GetMasterOptions": true,
	"GetMyPermissions": true, "GetProfile": true, "GetRolePermissions": true,
	"GetSettings": true, "GetStatus": true, "GetSyncStatus": true,
	"GetUpdateInfo": true, "ImportArsipCSVText": true, "ListActivityLogs": true,
	"ListArsipDetail": true, "ListArsip": true, "ListBackupLogs": true,
	"ListJadwalRetensi": true, "ListPemberkasan": true, "ListPeminjaman": true,
	"ListPemusnahan": true, "ListPenyusutan": true, "ListPermissions": true,
	"ListRetensiExpiring": true, "ListRoles": true, "ListUsers": true,
	"MoveArsip": true, "PingBackend": true, "PrepareArsipDigitalUpload": true,
	"ProsesJadwalRetensi": true, "QueryArsipLaporan": true, "ReconnectDB": true,
	"RefreshMasterOptions": true, "RefreshPermissions": true, "RestoreBackupText": true,
	"RunSyncNow": true, "SaveJadwalRetensi": true, "SaveJenisArsip": true,
	"SaveKodeKlasifikasi": true, "SaveLokasiArsip": true, "SavePemberkasan": true,
	"SavePermission": true, "SaveRole": true, "SaveRolePermissions": true,
	"SaveUnitKerja": true, "SaveUser": true, "UpdateArsip": true,
	"UpdatePeminjamanStatus": true, "UpdatePemusnahanStatus": true,
	"UpdateProfile": true, "UploadArsipDigitalData": true,
}

// dispatchApp memanggil method App lewat refleksi dengan argumen JSON.
func dispatchApp(app *App, method string, args []json.RawMessage) (out interface{}, err error) {
	if !webAllowedMethods[method] {
		return nil, fmt.Errorf("metode %q tidak tersedia pada versi web", method)
	}
	mv := reflect.ValueOf(app).MethodByName(method)
	if !mv.IsValid() {
		return nil, fmt.Errorf("metode %q tidak ditemukan", method)
	}
	mt := mv.Type()
	if mt.NumIn() != len(args) {
		return nil, fmt.Errorf("metode %q membutuhkan %d argumen, diterima %d", method, mt.NumIn(), len(args))
	}
	in := make([]reflect.Value, mt.NumIn())
	for i := range args {
		ptr := reflect.New(mt.In(i))
		if len(args[i]) == 0 {
			args[i] = json.RawMessage("null")
		}
		if uerr := json.Unmarshal(args[i], ptr.Interface()); uerr != nil {
			return nil, fmt.Errorf("argumen %d metode %q tidak valid: %v", i+1, method, uerr)
		}
		in[i] = ptr.Elem()
	}
	defer func() {
		if rec := recover(); rec != nil {
			out = nil
			err = fmt.Errorf("kesalahan internal: %v", rec)
		}
	}()
	outs := mv.Call(in)
	if n := len(outs); n > 0 {
		if last := outs[n-1]; last.Type().Implements(reflect.TypeOf((*error)(nil)).Elem()) {
			if !last.IsNil() {
				return nil, last.Interface().(error)
			}
			if n == 1 {
				return nil, nil
			}
			return outs[0].Interface(), nil
		}
	}
	if len(outs) == 0 {
		return nil, nil
	}
	return outs[0].Interface(), nil
}

// ── Berkas digital ──────────────────────────────────────────────────────────

func handleDigital(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		workError(w, http.StatusMethodNotAllowed, "metode tidak diizinkan")
		return
	}
	uid := currentUserID(r)
	if uid == "" {
		workError(w, http.StatusUnauthorized, "silakan masuk untuk membuka berkas digital")
		return
	}
	ensureBootstrapped()
	id := strings.TrimPrefix(r.URL.Path, "/api/digital/")
	id = strings.TrimSpace(filepath.Base(id))
	if id == "" || id == "." || id == "/" {
		workError(w, http.StatusBadRequest, "id arsip tidak valid")
		return
	}
	app := newRequestApp(r)
	data, filename, contentType, err := app.readArsipDigital(id)
	if err != nil {
		workError(w, http.StatusNotFound, err.Error())
		return
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	safeName := strings.ReplaceAll(strings.ReplaceAll(filename, "\"", ""), "\r", "")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, safeName))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

// ── Static SPA (pengembangan lokal) ─────────────────────────────────────────

func staticDir() string {
	candidates := []string{
		filepath.Join("frontend", "dist"),
		"dist",
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "index.html")); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func handleStatic(w http.ResponseWriter, r *http.Request) {
	dist := staticDir()
	if dist == "" {
		workError(w, http.StatusNotFound,
			"bundle frontend belum dibangun — jalankan `npm run build` di folder frontend")
		return
	}
	clean := filepath.Clean("/" + r.URL.Path)
	file := filepath.Join(dist, clean)
	if st, err := os.Stat(file); err == nil && !st.IsDir() {
		http.ServeFile(w, r, file)
		return
	}
	// SPA fallback untuk rute hash/history.
	http.ServeFile(w, r, filepath.Join(dist, "index.html"))
}
