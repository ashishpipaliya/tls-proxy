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

// newDialer opens connections that are closed when the other side is gone, so the next request gets a new
// one. This is below TLS and HTTP: the browser fingerprint is unchanged.
func newDialer() net.Dialer {
	return net.Dialer{
		Control: func(network, address string, c syscall.RawConn) error {
			go closeWhenDead(c)
			return nil
		},
	}
}
