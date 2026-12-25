package app

import (
	"os"
	"os/signal"
	"syscall"
)

// waitForInterrupt 阻塞直到收到 Ctrl+C 或 SIGTERM。
func waitForInterrupt() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
}
