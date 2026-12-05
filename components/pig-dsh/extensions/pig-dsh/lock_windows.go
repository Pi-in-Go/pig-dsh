//go:build windows

package pigdsh

import (
	"fmt"
	"os"
)

func acquireSessionLock(lockPath string) (func(), error) {
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open session lock %s: %w", lockPath, err)
	}
	return func() {
		_ = f.Close()
	}, nil
}
