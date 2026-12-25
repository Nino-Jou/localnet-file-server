package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Port != "54000" {
		t.Fatalf("Port = %q, want 54000", cfg.Port)
	}
	if cfg.RootDir != "files" {
		t.Fatalf("RootDir = %q, want files", cfg.RootDir)
	}
	if cfg.MaxUploadGB != 10 {
		t.Fatalf("MaxUploadGB = %d, want 10", cfg.MaxUploadGB)
	}
}

func TestLoadMissingUsesDefaultsWithoutCreatingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != DefaultPort || cfg.RootDir != DefaultRootDir {
		t.Fatalf("Load() defaults = %+v", cfg)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Load() should not create missing config file, stat err = %v", err)
	}
}

func TestLoadRequiredMissingReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	if _, err := LoadRequired(path); err == nil {
		t.Fatal("LoadRequired() expected error for missing file")
	}
}

func TestLoadNormalizesEmptyRootDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"port":"1234","root_dir":"","max_upload_gb":0}`), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadRequired(path)
	if err != nil {
		t.Fatalf("LoadRequired() error = %v", err)
	}
	if cfg.Port != "1234" {
		t.Fatalf("Port = %q, want 1234", cfg.Port)
	}
	if cfg.RootDir != DefaultRootDir {
		t.Fatalf("RootDir = %q, want %q", cfg.RootDir, DefaultRootDir)
	}
	if cfg.MaxUploadGB != DefaultMaxUploadGB {
		t.Fatalf("MaxUploadGB = %d, want %d", cfg.MaxUploadGB, DefaultMaxUploadGB)
	}
}

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Default()
	want.Port = "55000"
	want.RootDir = filepath.Join("data", "files")
	if err := Save(path, want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := LoadRequired(path)
	if err != nil {
		t.Fatalf("LoadRequired() error = %v", err)
	}
	if got.Port != want.Port || got.RootDir != want.RootDir {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestResolveRootDir(t *testing.T) {
	base := t.TempDir()
	absDir := filepath.Join(base, "absolute-data")

	tests := []struct {
		name    string
		rootDir string
		want    string
	}{
		{name: "empty uses default files", rootDir: "", want: filepath.Join(base, "files")},
		{name: "relative files", rootDir: "files", want: filepath.Join(base, "files")},
		{name: "relative nested", rootDir: filepath.Join("data", "files"), want: filepath.Join(base, "data", "files")},
		{name: "absolute preserved", rootDir: absDir, want: absDir},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ResolveRootDir(base, tt.rootDir)
			if got != tt.want {
				t.Fatalf("ResolveRootDir(%q, %q) = %q, want %q", base, tt.rootDir, got, tt.want)
			}
		})
	}
}
