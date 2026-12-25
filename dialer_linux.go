package main

import (
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	checkEvery     = time.Second
	tcpEstablished = 1
)

// closeWhenDead shuts the connection once sent data has gone unacknowledged for deadConnTimeout, and
// returns when the connection is closed. TCP_USER_TIMEOUT is meant for this, but the phone server's kernel
// (4.14 ShockwaveKernel) accepts it, and the keep-alive times, without applying them.
func closeWhenDead(c syscall.RawConn) {
	var stalled time.Time // since when nothing more was acknowledged; zero: not stalled
	var acked uint64
	for {
		time.Sleep(checkEvery)
		var info *unix.TCPInfo
		var infoErr error
		err := c.Control(func(fd uintptr) { info, infoErr = unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO) })
		if err != nil || infoErr != nil {
			return // closed
		}
		progress := info.Bytes_acked != acked
		acked = info.Bytes_acked
		switch {
		case info.State != tcpEstablished || info.Unacked == 0 || progress:
			stalled = time.Time{}
		case stalled.IsZero():
			stalled = time.Now()
		case time.Since(stalled) >= deadConnTimeout:
			c.Control(func(fd uintptr) { unix.Shutdown(int(fd), unix.SHUT_RDWR) })
			return
		}
	}
}
