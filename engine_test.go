package main

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestEngineRecovery(t *testing.T) {
	// Invalid storage must return a diagnostic to the Android service, not exit.
	o := options{Home: t.TempDir(), Bind: "127.0.0.1", Mounts: "invalid"}
	if _, err := startEngine(o); err == nil {
		t.Fatal("accepted invalid mounts")
	}
	o.Mounts = ""
	for i := 0; i < 5; i++ {
		e, err := startEngine(o)
		if err != nil {
			t.Fatal(err)
		}
		c, err := net.Dial("tcp", "127.0.0.1:"+e.port)
		if err != nil {
			t.Fatal(err)
		}
		// Include an incomplete incoming HTTP request during shutdown.
		io.WriteString(c, "GET /api/state HTTP/1.1\r\n")
		done := make(chan struct{})
		go func() { e.stop(); e.stop(); close(done) }()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("stop hung")
		}
		c.Close()
		if conn, err := net.DialTimeout("tcp", "127.0.0.1:"+e.port, time.Second); err == nil {
			conn.Close()
			t.Fatal("listener still open")
		}
	}
}
