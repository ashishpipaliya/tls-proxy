//go:build !linux

package main

import "syscall"

// Only for Linux, where this runs in production.
func closeWhenDead(syscall.RawConn) {}
