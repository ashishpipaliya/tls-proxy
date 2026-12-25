//go:build !linux

package main

import "time"

// Only Linux (where this runs in production) has TCP_USER_TIMEOUT; elsewhere idle probes alone apply.
func setUserTimeout(uintptr, time.Duration) error { return nil }
