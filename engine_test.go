package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"strings"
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
		c, err := net.Dial("tcp", e.local)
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
		if conn, err := net.DialTimeout("tcp", e.local, time.Second); err == nil {
			conn.Close()
			t.Fatal("listener still open")
		}
	}
}

func TestRestartDoesNotRestoreGuests(t *testing.T) {
	o := options{Home: t.TempDir(), Bind: "127.0.0.1"}
	e, err := startEngine(o)
	if err != nil {
		t.Fatal(err)
	}
	defer e.stop()
	n := e.n
	n.loadOwners(8444)
	owner, guest, expired := token(), token(), token()
	n.sessions[owner] = session{true, time.Now().Add(time.Hour)}
	n.sessions[guest] = session{false, time.Now().Add(time.Hour)}
	n.sessions[expired] = session{true, time.Now().Add(-time.Hour)}
	n.rememberOwners()
	data, err := os.ReadFile(n.sessionFile)
	if err != nil || strings.Contains(string(data), owner) {
		t.Fatal("unsafe session storage")
	}
	n.sessions = map[string]session{}
	n.loadOwners(8444)
	if len(n.sessions) != 1 {
		t.Fatal("incorrect restored session count")
	}
	for _, k := range []string{owner, guest, expired, "sha256:" + fingerprint([]byte(owner))} {
		req, _ := http.NewRequest("GET", "http://"+e.local+"/api/state", nil)
		req.AddCookie(&http.Cookie{Name: cookie(e.local), Value: k})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if (k == owner) != (resp.StatusCode == 200) {
			t.Fatal("incorrect restored authorization")
		}
	}
}
