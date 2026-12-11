package main

// embeddedDotEnv sengaja kosong pada build web: konfigurasi versi website
// berasal dari Environment Variables platform hosting (Vercel), bukan dari
// berkas .env yang ditanam ke biner desktop.
var embeddedDotEnv = ""

// appVersion dapat diisi saat build web:
//
//	go build -tags web -ldflags "-X main.appVersion=v1.2.3" .
var appVersion = "1.0.0"
