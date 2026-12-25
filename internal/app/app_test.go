package app

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestParseArgsDefaults(t *testing.T) {
	t.Setenv(configEnvName, "")
	launchDir := t.TempDir()
	exeDir := t.TempDir()

	opts, err := parseArgs([]string{"console"}, launchDir, exeDir)
	if err != nil {
		t.Fatalf("parseArgs() error = %v", err)
	}
	if opts.Command != "console" {
		t.Fatalf("Command = %q, want console", opts.Command)
	}
	if opts.ConfigExplicit {
		t.Fatal("ConfigExplicit = true, want false")
	}
	want := filepath.Join(exeDir, configFileName)
	if opts.ConfigPath != want {
		t.Fatalf("ConfigPath = %q, want %q", opts.ConfigPath, want)
	}
}

func TestParseArgsExplicitRelativeConfig(t *testing.T) {
	t.Setenv(configEnvName, "")
	launchDir := t.TempDir()
	exeDir := t.TempDir()

	opts, err := parseArgs([]string{"install", "--config", filepath.Join("conf", "app.json")}, launchDir, exeDir)
	if err != nil {
		t.Fatalf("parseArgs() error = %v", err)
	}
	if !opts.ConfigExplicit {
		t.Fatal("ConfigExplicit = false, want true")
	}
	want := filepath.Join(launchDir, "conf", "app.json")
	if opts.ConfigPath != want {
		t.Fatalf("ConfigPath = %q, want %q", opts.ConfigPath, want)
	}
}

func TestParseArgsConfigEqualsAndEnv(t *testing.T) {
	launchDir := t.TempDir()
	exeDir := t.TempDir()
	t.Setenv(configEnvName, "")

	custom := filepath.Join(t.TempDir(), "custom.json")
	opts, err := parseArgs([]string{"--config=" + custom}, launchDir, exeDir)
	if err != nil {
		t.Fatalf("parseArgs() error = %v", err)
	}
	if !opts.ConfigExplicit || opts.ConfigPath != filepath.Clean(custom) {
		t.Fatalf("opts = %+v", opts)
	}

	t.Setenv(configEnvName, filepath.Join("env", "config.json"))
	opts, err = parseArgs(nil, launchDir, exeDir)
	if err != nil {
		t.Fatalf("parseArgs() env error = %v", err)
	}
	want := filepath.Join(launchDir, "env", "config.json")
	if !opts.ConfigExplicit || opts.ConfigPath != want {
		t.Fatalf("opts = %+v, want config %q", opts, want)
	}
}

func TestParseArgsErrorsAndHelp(t *testing.T) {
	t.Setenv(configEnvName, "")
	launchDir := t.TempDir()
	exeDir := t.TempDir()

	if _, err := parseArgs([]string{"--help"}, launchDir, exeDir); !errors.Is(err, errHelp) {
		t.Fatalf("--help error = %v, want errHelp", err)
	}
	if _, err := parseArgs([]string{"--config"}, launchDir, exeDir); err == nil {
		t.Fatal("missing --config value should fail")
	}
	if _, err := parseArgs([]string{"unknown"}, launchDir, exeDir); err == nil {
		t.Fatal("unknown command should fail")
	}
}
