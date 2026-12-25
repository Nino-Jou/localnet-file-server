package app

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/windows/svc"
)

// waitForInterrupt 阻塞直到收到 Ctrl+C 或 SIGTERM。
func waitForInterrupt() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
}

// fileService 实现 svc.Handler 接口。
type fileService struct{}

// Execute 是 Windows 服务的入口，由 SCM 调用。
func (m *fileService) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (ssec bool, errno uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown

	changes <- svc.Status{State: svc.StartPending}

	shutdown, err := loadAndServe()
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
