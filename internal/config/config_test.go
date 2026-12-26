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
	if cfg.DataDir != "data" {
		t.Fatalf("DataDir = %q, want data", cfg.DataDir)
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
	if cfg.DataDir != DefaultDataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, DefaultDataDir)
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

func TestResolveDataDir(t *testing.T) {
	base := t.TempDir()
	if got, want := ResolveDataDir(base, ""), filepath.Join(base, "data"); got != want {
		t.Fatalf("ResolveDataDir empty = %q, want %q", got, want)
	}
	if got, want := ResolveDataDir(base, "custom"), filepath.Join(base, "custom"); got != want {
		t.Fatalf("ResolveDataDir relative = %q, want %q", got, want)
	}
	absDir := filepath.Join(base, "abs-data")
	if got := ResolveDataDir(base, absDir); got != absDir {
		t.Fatalf("ResolveDataDir absolute = %q, want %q", got, absDir)
	}
}
