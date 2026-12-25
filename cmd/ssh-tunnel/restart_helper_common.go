package main

import "fmt"

type parentWaitTimeoutError struct {
	pid int
}

func (e *parentWaitTimeoutError) Error() string {
	return fmt.Sprintf("timed out waiting for parent process %d to exit", e.pid)
}
