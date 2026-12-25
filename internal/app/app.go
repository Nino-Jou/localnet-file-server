package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"file-server/internal/config"
	"file-server/internal/server"
	"file-server/internal/version"

	"golang.org/x/sys/windows/svc"
)

const configFileName = "config.json"

// 运行期全局状态（供 Windows 服务回调使用）。
var (
	activeCfg *config.Config
	workDir   string
)

// Run 是程序主入口，负责分发命令行子命令与 Windows 服务/控制台模式。
func Run() {
	initWorkDir()

	// 命令行子命令（用于安装/卸载/调试 Windows 服务）。
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install":
			runInstall()
			return
		case "uninstall":
			runUninstall()
			return
		case "console", "run":
			// 强制以控制台模式运行（便于调试）。
			runAsConsole()
			return
		}
	}

	// 判断是否由 Windows 服务控制管理器启动。
	isService, err := svc.IsWindowsService()
	if err != nil {
		log.Fatalf("detect service mode failed: %v", err)
	}
	if isService {
		if err := svc.Run(serviceName(), &fileService{}); err != nil {
			log.Fatalf("service run failed: %v", err)
		}
		return
	}

	// 非服务模式：按普通控制台程序运行。
	runAsConsole()
}

// initWorkDir 以可执行文件所在目录作为工作目录，
// 保证服务/计划任务/双击运行时都能找到 config.json。
func initWorkDir() {
	exePath, err := os.Executable()
	if err == nil {
		workDir = filepath.Dir(exePath)
	} else {
		workDir, _ = os.Getwd()
	}
	_ = os.Chdir(workDir)
}

// loadAndServe 加载配置、构造 Server 并启动 HTTP 监听。
// 返回一个 shutdown 函数供调用方优雅关闭。
func loadAndServe() (shutdown func(), err error) {
	cfgPath := filepath.Join(workDir, configFileName)
	c, err := config.Load(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("load config failed: %w", err)
	}
	activeCfg = c

	srv, err := server.New(server.Options{
		RootDir:     c.RootDir,
		Port:        c.Port,
		MaxUploadGB: c.MaxUploadGB,
		PublicURL:   c.PublicURL,
	})
	if err != nil {
		return nil, fmt.Errorf("init file server failed: %w", err)
	}

	httpServer := &http.Server{
		Addr:              ":" + c.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("file server started: http://0.0.0.0:%s  root: %s  version: v%s", c.Port, c.RootDir, version.Version)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	// 稍微等一下，若端口占用会很快返回错误。
	select {
	case e := <-errCh:
		return nil, fmt.Errorf("http server start failed: %w", e)
	case <-time.After(300 * time.Millisecond):
	}

	shutdown = func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}
	return shutdown, nil
}

// runAsConsole 在控制台前台运行。
func runAsConsole() {
	shutdown, err := loadAndServe()
	if err != nil {
		log.Fatalf("%v", err)
	}
	log.Println("Press Ctrl+C to exit")
	waitForInterrupt()
	if shutdown != nil {
		shutdown()
	}
	log.Println("Exited")
}

func serviceName() string {
	// 服务名在安装时写入注册表，svc.Run 需要一致的名字。
	if activeCfg != nil && activeCfg.ServiceName != "" {
		return activeCfg.ServiceName
	}
	// 尝试从配置文件读取。
	if c, err := config.Load(filepath.Join(workDir, configFileName)); err == nil && c.ServiceName != "" {
		return c.ServiceName
	}
	return config.DefaultServiceName
}
