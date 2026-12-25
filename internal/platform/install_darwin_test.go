//go:build darwin

package platform

import (
	"strings"
	"testing"

	"file-server/internal/config"
)

func TestRenderDarwinPlist(t *testing.T) {
	opts := InstallOptions{
		ExecutablePath: "/usr/local/opt/localnet-file-server/file_server",
		ConfigPath:     "/usr/local/etc/localnet-file-server/config.json",
		ConfigExplicit: true,
		Config:         config.Default(),
	}
	plist := renderDarwinPlist(opts)

	wants := []string{
		"<key>Label</key>",
		"<string>" + darwinLabel + "</string>",
		"<string>/usr/local/opt/localnet-file-server/file_server</string>",
		"<string>--config</string>",
		"<string>/usr/local/etc/localnet-file-server/config.json</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
		"<string>/Library/Logs/LocalNetFileServer/stdout.log</string>",
	}
	for _, want := range wants {
		if !strings.Contains(plist, want) {
			t.Fatalf("plist missing %q:\n%s", want, plist)
		}
	}
}

func TestRenderDarwinPlistEscapesXML(t *testing.T) {
	opts := InstallOptions{
		ExecutablePath: "/tmp/a&b/file_server",
		Config:         config.Default(),
	}
	plist := renderDarwinPlist(opts)
	if !strings.Contains(plist, "<string>/tmp/a&amp;b/file_server</string>") {
		t.Fatalf("plist did not escape XML:\n%s", plist)
	}
	if strings.Contains(plist, "--config") {
		t.Fatalf("plist should not pass --config when config is default:\n%s", plist)
	}
}
