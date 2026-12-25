package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"file-server/internal/config"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// runInstall 以当前可执行文件注册为开机自启的 Windows 服务。
// 需以管理员权限运行。
func runInstall() {
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("get executable path failed: %v", err)
	}
	exePath, _ = filepath.Abs(exePath)

	c, err := config.Load(filepath.Join(workDir, configFileName))
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	m, err := mgr.Connect()
	if err != nil {
		log.Fatalf("connect service manager failed (run as Administrator): %v", err)
	}
	defer m.Disconnect()

	// 若已存在则先尝试删除旧服务。
	if s, err := m.OpenService(c.ServiceName); err == nil {
		s.Close()
		fmt.Printf("service %q already exists, removing old one...\n", c.ServiceName)
		_ = uninstallService(m, c.ServiceName)
	}

	s, err := m.CreateService(c.ServiceName, exePath, mgr.Config{
		DisplayName: c.ServiceDisplayName,
		Description: c.ServiceDescription,
		StartType:   mgr.StartAutomatic,
	})
	if err != nil {
		log.Fatalf("create service failed: %v", err)
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		log.Printf("service installed but failed to start: %v", err)
	} else {
		fmt.Println("Service installed and started.")
	}

	fmt.Printf("Service name: %s\n", c.ServiceName)
	fmt.Printf("Display name: %s\n", c.ServiceDisplayName)
	fmt.Printf("Executable:   %s\n", exePath)
	fmt.Printf("Config: port %s, root %s\n", c.Port, c.RootDir)
	fmt.Println("Tip: use `sc query " + c.ServiceName + "` to check status; run the exe with `uninstall` to remove.")
}

// runUninstall 停止并删除服务。需管理员权限。
func runUninstall() {
	c, err := config.Load(filepath.Join(workDir, configFileName))
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	m, err := mgr.Connect()
	if err != nil {
		log.Fatalf("connect service manager failed (run as Administrator): %v", err)
	}
	defer m.Disconnect()

	if err := uninstallService(m, c.ServiceName); err != nil {
		log.Fatalf("uninstall service failed: %v", err)
	}
	fmt.Printf("Service %q uninstalled.\n", c.ServiceName)
}

func uninstallService(m *mgr.Mgr, name string) error {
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
