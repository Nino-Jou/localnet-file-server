package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultPort 默认监听端口。
	DefaultPort = "54000"
	// DefaultRootDir 默认文件根目录，相对于可执行文件所在目录。
	DefaultRootDir = "files"
	// DefaultMaxUploadGB 默认单次上传大小上限（GB）。
	DefaultMaxUploadGB int64 = 10
	// DefaultServiceName 默认 Windows 服务名。
	DefaultServiceName = "GoFileServer"
	// DefaultServiceDisplayName 默认 Windows 服务显示名。
	DefaultServiceDisplayName = "Go File Server"
	// DefaultServiceDescription 默认 Windows 服务描述。
	DefaultServiceDescription = "HTTP file server for upload / download / list (port 54000)."
)

// Config 服务配置。
type Config struct {
	// Port 监听端口（仅数字，例如 "54000"）。
	Port string `json:"port"`
	// RootDir 文件根目录，相对于可执行文件所在目录，例如 "files"；也可使用绝对路径。
	RootDir string `json:"root_dir"`
	// PublicURL 对外访问地址（用于二维码/分享链接），例如 "http://192.168.1.10:54000"。
	// 留空则自动使用本机局域网 IP + 端口。
	PublicURL string `json:"public_url"`
	// MaxUploadGB 单次上传大小上限（GB）。
	MaxUploadGB int64 `json:"max_upload_gb"`
	// ServiceName Windows 服务名（用于注册/卸载）。
	ServiceName string `json:"service_name"`
	// ServiceDisplayName Windows 服务显示名。
	ServiceDisplayName string `json:"service_display_name"`
	// ServiceDescription Windows 服务描述。
	ServiceDescription string `json:"service_description"`
}

// Default 返回带默认值的配置。
func Default() *Config {
	return &Config{
		Port:               DefaultPort,
		RootDir:            DefaultRootDir,
		PublicURL:          "",
		MaxUploadGB:        DefaultMaxUploadGB,
		ServiceName:        DefaultServiceName,
		ServiceDisplayName: DefaultServiceDisplayName,
		ServiceDescription: DefaultServiceDescription,
	}
}

// Load 从指定路径加载配置。
// 文件不存在时返回默认配置且不报错，也不会自动写入文件。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return nil, err
	}
	return decode(data)
}

// LoadRequired 从指定路径加载配置，文件必须存在。
func LoadRequired(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decode(data)
}

// Save 将配置以缩进 JSON 写入指定路径。
func Save(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// ResolveRootDir 将配置中的根目录解析为绝对路径。
// 空值或相对路径均相对于 baseDir（通常为可执行文件所在目录）解析。
func ResolveRootDir(baseDir, rootDir string) string {
	rootDir = strings.TrimSpace(rootDir)
	if rootDir == "" {
		rootDir = DefaultRootDir
	}
	if !filepath.IsAbs(rootDir) {
		rootDir = filepath.Join(baseDir, rootDir)
	}
	if abs, err := filepath.Abs(rootDir); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(rootDir)
}

func decode(data []byte) (*Config, error) {
	// 兼容带 UTF-8 BOM 的配置文件（例如 Windows 记事本保存的文件）。
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	normalize(cfg)
	return cfg, nil
}

func normalize(cfg *Config) {
	if cfg.Port == "" {
		cfg.Port = DefaultPort
	}
	if cfg.RootDir == "" {
		cfg.RootDir = DefaultRootDir
	}
	if cfg.MaxUploadGB <= 0 {
		cfg.MaxUploadGB = DefaultMaxUploadGB
	}
	if cfg.ServiceName == "" {
		cfg.ServiceName = DefaultServiceName
	}
	if cfg.ServiceDisplayName == "" {
		cfg.ServiceDisplayName = DefaultServiceDisplayName
	}
	if cfg.ServiceDescription == "" {
		cfg.ServiceDescription = DefaultServiceDescription
	}
}
