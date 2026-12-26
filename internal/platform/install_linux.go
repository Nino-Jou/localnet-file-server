//go:build linux

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"file-server/internal/config"
)

const (
	linuxServiceName = "localnet-file-server"
	linuxServiceUser = "localnet-file-server"
	linuxUnitPath    = "/etc/systemd/system/" + linuxServiceName + ".service"
)

// Install 生成并启用 systemd 服务。
func Install(opts InstallOptions) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if opts.Config == nil {
		return fmt.Errorf("config is required")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("systemctl not found: only systemd is supported on Linux")
	}

	uid, gid, err := ensureLinuxServiceUser(linuxServiceUser)
	if err != nil {
		return err
	}

	exeDir := filepath.Dir(opts.ExecutablePath)
	rootDir := config.ResolveRootDir(exeDir, opts.Config.RootDir)
	dataDir := config.ResolveDataDir(exeDir, opts.Config.DataDir)
	for _, dir := range []string{rootDir, dataDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create dir %q failed: %w", dir, err)
		}
		if err := os.Chown(dir, uid, gid); err != nil {
			return fmt.Errorf("set owner of dir %q failed: %w", dir, err)
		}
	}

	unit := renderLinuxUnit(opts)
	if err := os.WriteFile(linuxUnitPath, []byte(unit), 0644); err != nil {
		return fmt.Errorf("write systemd unit failed: %w", err)
	}
	if err := runCommand("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := runCommand("systemctl", "enable", linuxServiceName); err != nil {
		return err
	}
	if err := runCommand("systemctl", "restart", linuxServiceName); err != nil {
		return err
	}

	fmt.Printf("Service %q installed and started.\n", linuxServiceName)
	fmt.Printf("Unit file: %s\n", linuxUnitPath)
	fmt.Printf("Service user: %s\n", linuxServiceUser)
	fmt.Printf("Executable: %s\n", opts.ExecutablePath)
	fmt.Printf("Root dir: %s\n", rootDir)
	fmt.Printf("Data dir: %s\n", dataDir)
	fmt.Println("Tip: use `systemctl status " + linuxServiceName + "` to check status; use `journalctl -u " + linuxServiceName + "` for logs.")
	return nil
}

// Uninstall 停止、禁用并删除 systemd 服务。
func Uninstall(cfg *config.Config) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("systemctl not found: only systemd is supported on Linux")
	}

	_ = runCommand("systemctl", "disable", "--now", linuxServiceName)
	if err := os.Remove(linuxUnitPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove systemd unit failed: %w", err)
	}
	if err := runCommand("systemctl", "daemon-reload"); err != nil {
		return err
	}
	fmt.Printf("Service %q uninstalled.\n", linuxServiceName)
	return nil
}

func ensureLinuxServiceUser(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		if _, lookErr := exec.LookPath("useradd"); lookErr != nil {
			return 0, 0, fmt.Errorf("service user %q not found and useradd is unavailable", name)
		}
		if err := runCommand("useradd", "--system", "--user-group", "--no-create-home", "--shell", "/bin/false", name); err != nil {
			return 0, 0, fmt.Errorf("create service user failed: %w", err)
		}
		u, err = user.Lookup(name)
		if err != nil {
			return 0, 0, fmt.Errorf("lookup service user failed: %w", err)
		}
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, fmt.Errorf("parse service user uid failed: %w", err)
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return 0, 0, fmt.Errorf("parse service user gid failed: %w", err)
	}
	return uid, gid, nil
}

func renderLinuxUnit(opts InstallOptions) string {
	exeDir := filepath.Dir(opts.ExecutablePath)
	execStart := systemdQuote(opts.ExecutablePath)
	if opts.ConfigExplicit {
		execStart += " --config " + systemdQuote(opts.ConfigPath)
	}
	description := strings.ReplaceAll(strings.TrimSpace(opts.Config.ServiceDisplayName), "\n", " ")
	if description == "" {
		description = "LocalNet File Server"
	}
	description = strings.ReplaceAll(description, "%", "%%")

	return fmt.Sprintf(`[Unit]
Description=%s
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=%s
Group=%s
WorkingDirectory=%s
ExecStart=%s
Restart=on-failure
RestartSec=3
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
`, description, linuxServiceUser, linuxServiceUser, systemdQuote(exeDir), execStart)
}

func systemdQuote(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
