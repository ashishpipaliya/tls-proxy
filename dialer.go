package main

import (
	"net"
	"syscall"
	"time"
)

// deadConnTimeout is how long sent data may go unanswered before the connection is dropped.
// Every request to a site shares one HTTP/2 connection. When the network goes away under it (Wi-Fi drop,
// new IP), nothing closes it: requests kept queueing on the dead connection until TCP gave up, about
// 15 minutes later. Shorter than callers' own timeouts, longer than a brief Wi-Fi stall.
const deadConnTimeout = 10 * time.Second

// newDialer opens connections that notice when the other side is gone, so the next request gets a new one.
// This is below TLS and HTTP: the browser fingerprint is unchanged.
func newDialer() net.Dialer {
	return net.Dialer{
		// An idle connection: probe it, so it is already gone when the next request comes.
		KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3},
		// A busy one: keep-alive never runs while sent data is unanswered, this does.
		Control: func(network, address string, c syscall.RawConn) error {
			// Best effort: without the option the connection still works, as before.
			_ = c.Control(func(fd uintptr) { _ = setUserTimeout(fd, deadConnTimeout) })
			return nil
		},
	}
}
