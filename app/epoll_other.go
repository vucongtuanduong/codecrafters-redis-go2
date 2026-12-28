//go:build !linux

package main

import "fmt"

func runEventLoop() error {
	return fmt.Errorf("single-threaded epoll server is not supported on this platform")
}
