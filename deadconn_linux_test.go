package main

import (
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The network goes away under a live HTTP/2 connection without closing it (25 Dec 2026: Wi-Fi drop, every
// request to one site then timed out for 12 minutes): requests must get through on a new one soon after.
func TestRecoversFromDeadConnection(t *testing.T) {
	var mu sync.Mutex
	conns := map[string]net.Conn{}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.Proto+" "+r.RemoteAddr)
	}))
	srv.EnableHTTP2 = true
	srv.Config.ConnState = func(c net.Conn, s http.ConnState) {
		mu.Lock()
		defer mu.Unlock()
		conns[c.RemoteAddr().String()] = c
	}
	srv.StartTLS()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600)
	t.Setenv("SSL_CERT_FILE", ca)

	ask := func() (body, errText string) {
		in, _ := json.Marshal(Request{URL: srv.URL, Method: "GET", Profile: "chrome_146"})
		rec := httptest.NewRecorder()
		handleJSONRequest(rec, httptest.NewRequest("POST", "/request", strings.NewReader(string(in))))
		var out Response
		json.Unmarshal(rec.Body.Bytes(), &out)
		s, _ := out.Body.(string)
		return s, out.Error
	}

	first, e := ask()
	if !strings.HasPrefix(first, "HTTP/2.0 ") {
		t.Fatalf("first request: %q %s", first, e)
	}
	if again, _ := ask(); again != first {
		t.Fatalf("connection isn't shared: %q then %q", first, again)
	}

	// From now on the server's side of that one connection receives nothing, and acknowledges nothing.
	mu.Lock()
	dead := conns[strings.TrimPrefix(first, "HTTP/2.0 ")]
	mu.Unlock()
	raw, err := dead.(*tls.Conn).NetConn().(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	raw.Control(func(fd uintptr) {
		err = syscall.AttachLsf(int(fd), []syscall.SockFilter{{Code: syscall.BPF_RET | syscall.BPF_K, K: 0}})
	})
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	limit := deadConnTimeout + 5*time.Second
	for {
		body, e := ask()
		took := time.Since(start).Round(100 * time.Millisecond)
		if body != "" && body != first {
			t.Logf("back after %s on a new connection", took)
			if took > limit {
				t.Errorf("took %s, want under %s", took, limit)
			}
			return
		}
		t.Logf("%s: %s", took, e)
		if took > 65*time.Second {
			t.Fatal("still stuck on the dead connection")
		}
		time.Sleep(time.Second)
	}
}

// A quiet connection, and one whose server is slow to answer but still acknowledges, are left alone.
func TestKeepsQuietAndSlowConnections(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 1)
		c.Read(buf)
		time.Sleep(deadConnTimeout + 3*time.Second)
		c.Write(buf)
	}()
	d := newDialer()
	c, err := d.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	time.Sleep(3 * time.Second)
	c.Write([]byte("x"))
	if _, err := c.Read(make([]byte, 1)); err != nil {
		t.Fatalf("slow answer lost: %v", err)
	}
}
