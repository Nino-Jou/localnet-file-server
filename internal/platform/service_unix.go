//go:build linux || darwin

package platform

import "fmt"

// IsService 在 Linux / macOS 上不使用 Windows 服务模式。
// 进程由 systemd 或 launchd 在前台托管。
func IsService() (bool, error) {
	return false, nil
}

// RunService 仅在 Windows 上可用。
func RunService(name string, start func() (func(), error)) error {
	return fmt.Errorf("native service mode is only available on Windows")
}
