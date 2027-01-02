package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestChrome(t *testing.T) {
	if os.Getenv("TOFO_BROWSER") == "" {
		t.Skip("TOFO_BROWSER enables Playwright")
	}
	n := runNode(t, options{Home: t.TempDir(), Dir: t.TempDir(), Alias: "Docs"}).n
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/phone.txt", []byte("sent from phone"), 0600); err != nil {
		t.Fatal(err)
	}
	phone := runNode(t, options{Home: t.TempDir(), Dir: dir, Alias: "Camera", Name: "Phone"}).n
	n.noteBeacon("https://192.168.1.8:8443", time.Now())
	var l struct{ Token string }
	json.Unmarshal([]byte(n.control(`{"Op":"bind"}`)), &l)
	done := make(chan struct{})
	defer close(done)
	for _, target := range []*node{n, phone} {
		go func() {
			for {
				select {
				case <-done:
					return
				case <-time.After(100 * time.Millisecond):
					var q struct{ Pending []door }
					json.Unmarshal([]byte(target.control(`{"Op":"list"}`)), &q)
					for _, r := range q.Pending {
						res := ""
						if target == phone {
							res = phone.resources()[0].resource
						}
						target.control(fmt.Sprintf(`{"Op":"approve","ID":%q,"Resources":%q}`, r.ID, res))
					}
				}
			}
		}()
	}
	cmd := exec.Command("python3", "tests/alpha3.py", n.probeAddr, l.Token, phone.probeAddr)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%s %v", out, e)
	} else {
		t.Log(string(out))
	}
}
