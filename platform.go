package main

import (
	"context"
	"fmt"
)

// fileFilter adalah bentuk netral filter dialog berkas. Versi web tidak pernah
// membuka dialog OS: berkas dipilih di browser lalu diunggah ke API.
type fileFilter struct {
	DisplayName string
	Pattern     string
}

func platformQuit(ctx context.Context) {}

func platformSaveFileDialog(ctx context.Context, title, defaultFilename string, filters []fileFilter) (string, error) {
	return "", fmt.Errorf("dialog simpan berkas hanya tersedia pada aplikasi desktop")
}

func platformOpenFileDialog(ctx context.Context, title string, filters []fileFilter) (string, error) {
	return "", fmt.Errorf("dialog pilih berkas hanya tersedia pada aplikasi desktop")
}
