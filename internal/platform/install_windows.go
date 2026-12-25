//go:build windows

package platform

import (
	"fmt"
	"time"

	"file-server/internal/config"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// Install 以当前可执行文件注册为开机自启的 Windows 服务。
func Install(opts InstallOptions) error {
	if opts.Config == nil {
		return fmt.Errorf("config is required")
	}
	c := opts.Config

	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager failed (run as Administrator): %w", err)
	}
	defer m.Disconnect()

	// 若已存在则先尝试删除旧服务。
	if s, err := m.OpenService(c.ServiceName); err == nil {
		s.Close()
		fmt.Printf("Service %q already exists, removing old one...\n", c.ServiceName)
		_ = uninstallWindowsService(m, c.ServiceName)
	}

	var args []string
	if opts.ConfigExplicit {
		args = append(args, "--config", opts.ConfigPath)
	}

	s, err := m.CreateService(c.ServiceName, opts.ExecutablePath, mgr.Config{
		DisplayName: c.ServiceDisplayName,
		Description: c.ServiceDescription,
		StartType:   mgr.StartAutomatic,
	}, args...)
	if err != nil {
		return fmt.Errorf("create service failed: %w", err)
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		fmt.Printf("Service installed but failed to start: %v\n", err)
	} else {
		fmt.Println("Service installed and started.")
	}

	fmt.Printf("Service name: %s\n", c.ServiceName)
	fmt.Printf("Display name: %s\n", c.ServiceDisplayName)
	fmt.Printf("Executable:   %s\n", opts.ExecutablePath)
	fmt.Printf("Config: port %s, root %s\n", c.Port, c.RootDir)
	fmt.Println("Tip: use `sc query " + c.ServiceName + "` to check status; run the exe with `uninstall` to remove.")
	return nil
}

// Uninstall 停止并删除 Windows 服务。
func Uninstall(cfg *config.Config) error {
	if cfg == nil {
		return fmt.Errorf("config is required")
	}

	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect service manager failed (run as Administrator): %w", err)
	}
	defer m.Disconnect()

	if err := uninstallWindowsService(m, cfg.ServiceName); err != nil {
		return fmt.Errorf("uninstall service failed: %w", err)
	}
	fmt.Printf("Service %q uninstalled.\n", cfg.ServiceName)
	return nil
}

func uninstallWindowsService(m *mgr.Mgr, name string) error {
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("open service failed: %w", err)
	}
	defer s.Close()

	if _, err := s.Control(svc.Stop); err == nil {
		// 等待服务停止（最多 10 秒）。
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			st, qerr := s.Query()
			if qerr != nil || st.State == svc.Stopped {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	return s.Delete()
}
