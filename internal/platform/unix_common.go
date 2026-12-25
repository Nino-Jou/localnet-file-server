//go:build linux || darwin

package platform

import (
	"fmt"
	"os"
)

func requireRoot() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("this operation requires root privileges; run with sudo")
	}
	return nil
}
