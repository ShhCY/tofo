package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNativeOnlyAndQuick(t *testing.T) {
	n := runNode(t, options{Home: t.TempDir()}).n
	if !strings.Contains(n.control(`{"Op":"health"}`), "Pending") {
		t.Fatal("TLS probe failed")
	}
	c := n.client(n.me)
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Transport: c.Transport, Jar: jar}
	call := func(path, body string, status int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req, _ := http.NewRequest(method, n.probeAddr+"/api/"+path, strings.NewReader(body))
		req.Header.Set("X-Tofo", "1")
		res, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s got %d %s", path, res.StatusCode, b)
		}
		return string(b)
	}
	call("login", "{}", 401)
	call("door-list", "{}", 403)
	call("door-policy", "{}", 403)
	call("state", "", 401)
	call("nearby", "", 401)
	request := call("door-request", "{}", 200)
	var r map[string]string
	json.Unmarshal([]byte(request), &r)
	payload := fmt.Sprintf(`{"Op":"approve","ID":%q}`, r["ID"])
	call("door-approve", payload, 403)
	if n.control(payload) != "{}" {
		t.Fatal("approval failed")
	}
	call("door-poll", request, 200)
	call("door-poll", request, 400)
	n.noteBeacon("https://192.168.1.7:8443", time.Now())
	if !strings.Contains(call("nearby", "", 200), "192.168.1.7") {
		t.Fatal("no discovery")
	}
	if !strings.Contains(call("state", "", 200), `"Quick":true`) {
		t.Fatal("quick missing")
	}
	call("drop?path=hello.txt", "hello", 200)
	var items []item
	json.Unmarshal([]byte(call("quick", "", 200)), &items)
	if len(items) != 1 {
		t.Fatal(items)
	}
	file := "file?path=" + url.QueryEscape(items[0].Path)
	if call(file, "", 200) != "hello" {
		t.Fatal("content")
	}
	call("withdraw?path="+url.QueryEscape(items[0].Path), "{}", 403)
	n.control(`{"Op":"policy","ID":"quick","Mode":"off"}`)
	call(file, "", 403)
	call("drop?path=test", "hello", 403)
	n.control(`{"Op":"policy","ID":"guest","Mode":"off"}`)
	call("state", "", 401)
	call("nearby", "", 401)
	call("door-request", "{}", 400)
}
func TestBootstrap(t *testing.T) {
	n := runNode(t, options{Home: t.TempDir()}).n
	root, user := newKey()
	term, pub := newKey()
	var link struct{ Token string }
	json.Unmarshal([]byte(n.control(`{"Op":"bind"}`)), &link)
	login := func(bind string) int {
		nonce := token()
		a := n.acl
		a.Lock()
		a.challenges[nonce] = time.Now().Unix() + 60
		a.Unlock()
		body, _ := json.Marshal(accountInput{Name: "Shh", Account: user, Terminal: pub, Nonce: nonce, Bind: bind, Cert: signed(root, "tofo-terminal-v1:"+pub), Proof: signed(term, "tofo-login-v1:"+n.me.ID+":"+nonce), Signature: signed(term, "tofo-node-v2:"+n.me.ID)})
		req, _ := http.NewRequest("POST", n.probeAddr+"/api/account-authenticate", strings.NewReader(string(body)))
		req.Header.Set("X-Tofo", "1")
		res, e := n.client(n.me).Do(req)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if login("yes") == 200 || n.acl.bound() {
		t.Fatal("remote owner claim")
	}
	if login(link.Token) != 200 || !n.acl.bound() || login(link.Token) == 200 {
		t.Fatal("token not single use")
	}
}

func TestDiscoveryIsOnlyAnExpiringAddressHint(t *testing.T) {
	n := runNode(t, options{Home: t.TempDir()}).n
	now := time.Now()
	n.noteBeacon(n.urls[0], now)
	if len(n.visibleBeacons(now)) != 0 {
		t.Fatal("self included")
	}
	for i := 1; i <= 50; i++ {
		n.noteBeacon(fmt.Sprintf("https://192.168.1.%d:8443", i), now)
	}
	if len(n.visibleBeacons(now)) != 32 || len(n.paired()) != 0 {
		t.Fatal("discovery granted access or exceeded limit")
	}
	if len(n.visibleBeacons(now.Add(41*time.Second))) != 0 {
		t.Fatal("stale addresses")
	}
}
