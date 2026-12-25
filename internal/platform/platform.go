package platform

import "file-server/internal/config"

// InstallOptions 安装系统服务所需的参数。
type InstallOptions struct {
	ExecutablePath string
	ConfigPath     string
	ConfigExplicit bool
	Config         *config.Config
}
