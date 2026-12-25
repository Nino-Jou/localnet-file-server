//go:build linux

package platform

import (
	"strings"
	"testing"

	"file-server/internal/config"
)

func TestRenderLinuxUnit(t *testing.T) {
	cfg := config.Default()
	cfg.ServiceDisplayName = "Local Network File Server"

	opts := InstallOptions{
		ExecutablePath: "/opt/localnet-file-server/file_server",
		ConfigPath:     "/etc/localnet-file-server/config.json",
		ConfigExplicit: true,
		Config:         cfg,
	}
	unit := renderLinuxUnit(opts)

	wants := []string{
		"Description=Local Network File Server",
		"User=" + linuxServiceUser,
		"Group=" + linuxServiceUser,
		`WorkingDirectory="/opt/localnet-file-server"`,
		`ExecStart="/opt/localnet-file-server/file_server" --config "/etc/localnet-file-server/config.json"`,
		"Restart=on-failure",
		"WantedBy=multi-user.target",
	}
	for _, want := range wants {
		if !strings.Contains(unit, want) {
			t.Fatalf("unit missing %q:\n%s", want, unit)
		}
	}
}

func TestRenderLinuxUnitWithoutExplicitConfig(t *testing.T) {
	opts := InstallOptions{
		ExecutablePath: "/opt/localnet-file-server/file_server",
		Config:         config.Default(),
	}
	unit := renderLinuxUnit(opts)
	if strings.Contains(unit, "--config") {
		t.Fatalf("unit should not pass --config when config is default:\n%s", unit)
	}
}

func TestSystemdQuote(t *testing.T) {
	got := systemdQuote(`/opt/a b/%file".json`)
	want := `"/opt/a b/%%file\".json"`
	if got != want {
		t.Fatalf("systemdQuote = %q, want %q", got, want)
	}
}
