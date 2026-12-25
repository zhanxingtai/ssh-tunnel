//go:build !windows

package main

import (
	"errors"
	"syscall"
	"time"
)

func waitForProcessExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		if time.Now().After(deadline) {
			return &parentWaitTimeoutError{pid: pid}
		}
		time.Sleep(100 * time.Millisecond)
	}
}
