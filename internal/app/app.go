package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"file-server/internal/clipboard"
	"file-server/internal/config"
	"file-server/internal/platform"
	"file-server/internal/server"
	"file-server/internal/version"
)

const (
	configFileName = "config.json"
	configEnvName  = "LOCALNET_FS_CONFIG"
)

const usageText = `Usage:
  file_server [console|run] [--config PATH]
  file_server install [--config PATH]
  file_server uninstall [--config PATH]

Options:
  --config PATH   Config file path (overrides LOCALNET_FS_CONFIG).
                  Default: config.json next to the executable.

Environment:
  LOCALNET_FS_CONFIG  Config file path when --config is not given.

If no config path is specified and the default config file is missing,
the server starts with default settings: port 54000, root directory
"files" next to the executable.
`

var errHelp = errors.New("help requested")

// 运行期全局状态。
var (
	activeCfg *config.Config
	workDir   string
	cli       cliOptions
)

type cliOptions struct {
	Command        string
	ConfigPath     string
	ConfigExplicit bool
}

// Run 是程序主入口，负责分发命令行子命令与服务/控制台模式。
func Run() {
	launchDir, _ := os.Getwd()
	initWorkDir()

	opts, err := parseArgs(os.Args[1:], launchDir, workDir)
	if err != nil {
		if errors.Is(err, errHelp) {
			fmt.Print(usageText)
			return
		}
		log.Fatalf("%v\n\n%s", err, usageText)
	}
	cli = opts

	switch opts.Command {
	case "install":
		runInstall()
		return
	case "uninstall":
		runUninstall()
		return
	case "console", "run":
		runAsConsole()
		return
	}

	// 判断是否由 Windows 服务控制管理器启动。
	isService, err := platform.IsService()
	if err != nil {
		log.Fatalf("detect service mode failed: %v", err)
	}
	if isService {
		if err := platform.RunService(serviceName(), loadAndServe); err != nil {
			log.Fatalf("service run failed: %v", err)
		}
		return
	}

	// 非服务模式：按普通控制台程序运行。
	runAsConsole()
}

// initWorkDir 以可执行文件所在目录作为工作目录。
func initWorkDir() {
	exePath, err := os.Executable()
	if err == nil {
		workDir = filepath.Dir(exePath)
	} else {
		workDir, _ = os.Getwd()
	}
	_ = os.Chdir(workDir)
}

func parseArgs(args []string, launchDir, exeDir string) (cliOptions, error) {
	opts := cliOptions{}
	configArg := ""

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			return opts, errHelp
		case arg == "--config" || arg == "-config":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("--config requires a path")
			}
			i++
			configArg = args[i]
		case strings.HasPrefix(arg, "--config="):
			configArg = strings.TrimPrefix(arg, "--config=")
			if configArg == "" {
				return opts, fmt.Errorf("--config requires a path")
			}
		case arg == "install" || arg == "uninstall" || arg == "console" || arg == "run":
			if opts.Command != "" {
				return opts, fmt.Errorf("duplicate command %q", arg)
			}
			opts.Command = arg
		default:
			return opts, fmt.Errorf("unknown argument %q", arg)
		}
	}

	if configArg == "" {
		configArg = strings.TrimSpace(os.Getenv(configEnvName))
	}
	if configArg != "" {
		if !filepath.IsAbs(configArg) {
			configArg = filepath.Join(launchDir, configArg)
		}
		abs, err := filepath.Abs(configArg)
		if err != nil {
			return opts, fmt.Errorf("resolve config path failed: %w", err)
		}
		opts.ConfigPath = filepath.Clean(abs)
		opts.ConfigExplicit = true
	} else {
		opts.ConfigPath = filepath.Join(exeDir, configFileName)
	}
	return opts, nil
}

func loadRuntimeConfig() (*config.Config, error) {
	if cli.ConfigExplicit {
		c, err := config.LoadRequired(cli.ConfigPath)
		if err != nil {
			return nil, fmt.Errorf("load config %q failed: %w", cli.ConfigPath, err)
		}
		return c, nil
	}
	c, err := config.Load(cli.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("load config %q failed: %w", cli.ConfigPath, err)
	}
	return c, nil
}

// loadAndServe 加载配置、构造 Server 并启动 HTTP 监听。
// 返回一个 shutdown 函数供调用方优雅关闭。
func loadAndServe() (shutdown func(), err error) {
	c, err := loadRuntimeConfig()
	if err != nil {
		return nil, err
	}
	activeCfg = c

	rootDir := config.ResolveRootDir(workDir, c.RootDir)
	dataDir := config.ResolveDataDir(workDir, c.DataDir)
	clipboardStore, err := clipboard.NewStore(filepath.Join(dataDir, "clipboard"))
	if err != nil {
		return nil, fmt.Errorf("init clipboard failed: %w", err)
	}

	srv, err := server.New(server.Options{
		RootDir:     rootDir,
		Port:        c.Port,
		MaxUploadGB: c.MaxUploadGB,
		PublicURL:   c.PublicURL,
		Clipboard:   clipboardStore,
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
		log.Printf("file server started: http://0.0.0.0:%s  root: %s  version: v%s", c.Port, rootDir, version.Version)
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

func runInstall() {
	c, err := loadRuntimeConfig()
	if err != nil {
		log.Fatalf("%v", err)
	}
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("get executable path failed: %v", err)
	}
	exePath, _ = filepath.Abs(exePath)

	if err := platform.Install(platform.InstallOptions{
		ExecutablePath: exePath,
		ConfigPath:     cli.ConfigPath,
		ConfigExplicit: cli.ConfigExplicit,
		Config:         c,
	}); err != nil {
		log.Fatalf("install service failed: %v", err)
	}
}

func runUninstall() {
	c, err := loadRuntimeConfig()
	if err != nil {
		log.Fatalf("%v", err)
	}
	if err := platform.Uninstall(c); err != nil {
		log.Fatalf("uninstall service failed: %v", err)
	}
}

func serviceName() string {
	if activeCfg != nil && activeCfg.ServiceName != "" {
		return activeCfg.ServiceName
	}
	if c, err := loadRuntimeConfig(); err == nil && c.ServiceName != "" {
		return c.ServiceName
	}
	return config.DefaultServiceName
}
