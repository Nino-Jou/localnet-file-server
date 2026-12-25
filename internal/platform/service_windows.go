//go:build windows

package platform

import (
	"log"

	"golang.org/x/sys/windows/svc"
)

// IsService 判断当前进程是否由 Windows 服务控制管理器启动。
func IsService() (bool, error) {
	return svc.IsWindowsService()
}

// RunService 以 Windows 服务模式运行程序。
func RunService(name string, start func() (func(), error)) error {
	return svc.Run(name, &windowsServiceHandler{start: start})
}

type windowsServiceHandler struct {
	start func() (func(), error)
}

func (h *windowsServiceHandler) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown

	changes <- svc.Status{State: svc.StartPending}

	shutdown, err := h.start()
	if err != nil {
		log.Printf("service start failed: %v", err)
		return false, 1
	}

	changes <- svc.Status{State: svc.Running, Accepts: accepted}
	log.Println("Windows service running")

	for req := range r {
		switch req.Cmd {
		case svc.Interrogate:
			changes <- req.CurrentStatus
		case svc.Stop, svc.Shutdown:
			log.Println("stop requested, shutting down...")
			changes <- svc.Status{State: svc.StopPending}
			if shutdown != nil {
				shutdown()
			}
			return false, 0
		}
	}
	return false, 0
}
