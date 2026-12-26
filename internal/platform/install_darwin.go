//go:build darwin

package platform

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"file-server/internal/config"
)

const (
	darwinLabel     = "com.localnet-file-server"
	darwinPlistPath = "/Library/LaunchDaemons/" + darwinLabel + ".plist"
	darwinLogDir    = "/Library/Logs/LocalNetFileServer"
)

// Install 生成并加载 LaunchDaemon。
func Install(opts InstallOptions) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if opts.Config == nil {
		return fmt.Errorf("config is required")
	}
	if _, err := exec.LookPath("launchctl"); err != nil {
		return fmt.Errorf("launchctl not found")
	}

	exeDir := filepath.Dir(opts.ExecutablePath)
	rootDir := config.ResolveRootDir(exeDir, opts.Config.RootDir)
	dataDir := config.ResolveDataDir(exeDir, opts.Config.DataDir)
	for _, dir := range []string{rootDir, dataDir, darwinLogDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create dir %q failed: %w", dir, err)
		}
	}

	plist := renderDarwinPlist(opts)
	if err := os.WriteFile(darwinPlistPath, []byte(plist), 0644); err != nil {
		return fmt.Errorf("write launchd plist failed: %w", err)
	}

	_ = runCommand("launchctl", "bootout", "system/"+darwinLabel)
	if err := runCommand("launchctl", "bootstrap", "system", darwinPlistPath); err != nil {
		return err
	}
	_ = runCommand("launchctl", "enable", "system/"+darwinLabel)

	fmt.Printf("Service %q installed and started.\n", darwinLabel)
	fmt.Printf("Plist file: %s\n", darwinPlistPath)
	fmt.Printf("Executable: %s\n", opts.ExecutablePath)
	fmt.Printf("Root dir: %s\n", rootDir)
	fmt.Printf("Data dir: %s\n", dataDir)
	fmt.Printf("Log dir: %s\n", darwinLogDir)
	fmt.Println("Tip: use `launchctl print system/" + darwinLabel + "` to check status.")
	return nil
}

// Uninstall 停止并删除 LaunchDaemon。
func Uninstall(cfg *config.Config) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if _, err := exec.LookPath("launchctl"); err != nil {
		return fmt.Errorf("launchctl not found")
	}

	_ = runCommand("launchctl", "bootout", "system/"+darwinLabel)
	if err := os.Remove(darwinPlistPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove launchd plist failed: %w", err)
	}
	fmt.Printf("Service %q uninstalled.\n", darwinLabel)
	return nil
}

func renderDarwinPlist(opts InstallOptions) string {
	exeDir := filepath.Dir(opts.ExecutablePath)
	args := []string{opts.ExecutablePath}
	if opts.ConfigExplicit {
		args = append(args, "--config", opts.ConfigPath)
	}

	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	b.WriteString("  <key>Label</key>\n  <string>" + xmlEscape(darwinLabel) + "</string>\n")
	b.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
	for _, arg := range args {
		b.WriteString("    <string>" + xmlEscape(arg) + "</string>\n")
	}
	b.WriteString("  </array>\n")
	b.WriteString("  <key>WorkingDirectory</key>\n  <string>" + xmlEscape(exeDir) + "</string>\n")
	b.WriteString("  <key>RunAtLoad</key>\n  <true/>\n")
	b.WriteString("  <key>KeepAlive</key>\n  <true/>\n")
	b.WriteString("  <key>StandardOutPath</key>\n  <string>" + xmlEscape(filepath.Join(darwinLogDir, "stdout.log")) + "</string>\n")
	b.WriteString("  <key>StandardErrorPath</key>\n  <string>" + xmlEscape(filepath.Join(darwinLogDir, "stderr.log")) + "</string>\n")
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
