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
	var l struct{ Token string }
	json.Unmarshal([]byte(n.control(`{"Op":"bind"}`)), &l)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
				var q struct{ Pending []door }
				json.Unmarshal([]byte(n.control(`{"Op":"list"}`)), &q)
				for _, r := range q.Pending {
					n.control(fmt.Sprintf(`{"Op":"approve","ID":%q}`, r.ID))
				}
			}
		}
	}()
	cmd := exec.Command("python3", "tests/alpha3.py", n.probeAddr, l.Token)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%s %v", out, e)
	} else {
		t.Log(string(out))
	}
}
