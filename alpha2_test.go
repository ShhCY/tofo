package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func runNode(t *testing.T, o options) *engine {
	t.Helper()
	o.Bind = "127.0.0.1"
	e, err := startEngine(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.stop)
	return e
}
func TestA8Identity(t *testing.T) {
	dir := t.TempDir()
	must(os.WriteFile(filepath.Join(dir, "kept"), []byte("original"), 0600))
	o := options{Home: t.TempDir()}
	start := func(alias, uid string, disabled bool) *engine {
		b, _ := json.Marshal([]mountSpec{{Dir: dir, Alias: alias, UID: uid, Disabled: disabled}})
		o.Mounts = string(b)
		return runNode(t, o)
	}
	e := start("Photos", "original", false)
	a := e.n.acl
	id := e.n.resources()[0].resource
	a.Lock()
	s := newRoom("test", visit{Account: "Shh"})
	s.Defaults = map[string]string{id: "read"}
	s.Members["Shh"].Grants[id] = "write"
	a.Rooms["test"] = s
	if !a.save(nil) {
		t.Fatal("sqlite")
	}
	a.Unlock()
	e.stop()
	e = start("Renamed", "original", true)
	e.stop()
	e = start("Renamed", "original", false)
	if e.n.resources()[0].resource != id {
		t.Fatal("rename reset")
	}
	e.stop()
	e = start("Renamed", "fresh", false)
	s = e.n.acl.Rooms["test"]
	if !s.Detached || e.n.resources()[0].resource == id || len(s.Defaults) != 0 || len(s.Members["Shh"].Grants) > 0 {
		t.Fatal("stale grants")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "kept")); string(b) != "original" {
		t.Fatal("source file changed")
	}
}
func TestA9Upgrade(t *testing.T) {
	for _, version := range []string{"v0.3.1", "alpha.1"} {
		t.Run(version, func(t *testing.T) {
			o := options{Home: t.TempDir(), Dir: t.TempDir(), Alias: "Docs"}
			legacy := identity{Group: "old", Peers: map[string]peer{"old": {ID: "old", Access: "write"}}}
			group := filepath.Join(o.Home, "group.json")
			must(persist(group, legacy))
			if version == "alpha.1" {
				a := openAccess(o.Home)
				a.Admin = "Shh"
				s := newRoom("Family", visit{Account: "Shh"})
				s.Members["Shh"].Grants[fingerprint([]byte(o.Dir+"\x00Docs"))] = "write"
				a.Rooms["test"] = s
				if !a.save(nil) {
					t.Fatal("write")
				}
				a.db.Close()
			}
			e := runNode(t, o)
			a := e.n.acl
			if len(e.n.paired()) != 0 || !a.Migration {
				t.Fatal("unconfirmed access")
			}
			if s := a.Rooms["test"]; s != nil && len(s.Members["Shh"].Grants) > 0 {
				t.Fatal("old mapping")
			}
			var backup struct{ Group identity }
			readJSON(filepath.Join(o.Home, "before-alpha2.json"), &backup)
			if backup.Group.Peers["old"].Access != "write" {
				t.Fatal("no backup")
			}
			e.stop()
			must(persist(group, backup.Group))
			e = runNode(t, o)
			if len(e.n.paired()) > 0 {
				t.Fatal("rollback revived legacy pairing")
			}
		})
	}
}
func TestA3Expired(t *testing.T) {
	e := runNode(t, options{Home: t.TempDir()})
	a := e.n.acl
	a.Lock()
	a.codes["123456"] = &enrollment{Secret: "key", Until: time.Now().Unix() - 1}
	a.Unlock()
	r := httptest.NewRequest("POST", "/api/enroll-poll", strings.NewReader(`{"Code":"123456","Secret":"key"}`))
	w := httptest.NewRecorder()
	e.n.enroll(w, r, "enroll-poll", "")
	if w.Code != 400 {
		t.Fatal("expired code")
	}
}
func newKey() (*ecdsa.PrivateKey, string) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(err)
	return k, base64.RawURLEncoding.EncodeToString(elliptic.Marshal(k.Curve, k.X, k.Y))
}
func signed(k *ecdsa.PrivateKey, msg string) string {
	sum := sha256.Sum256([]byte(msg))
	r, s, err := ecdsa.Sign(rand.Reader, k, sum[:])
	must(err)
	return base64.RawURLEncoding.EncodeToString(append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...))
}
func TestA4AutoConnect(t *testing.T) {
	master, account := newKey()
	setup := func() *node {
		e := runNode(t, options{Home: t.TempDir(), Dir: t.TempDir()})
		n := e.n
		k, pub := newKey()
		n.acl.Lock()
		n.acl.Admin = account
		n.acl.Binding = &binding{account, pub, signed(master, "tofo-terminal-v1:"+pub), signed(k, "tofo-node-v2:"+n.me.ID)}
		n.acl.Unlock()
		return n
	}
	a, b := setup(), setup()
	a.discoverNode(peer{ID: b.me.ID, Addr: b.probeAddr})
	if a.paired()[b.me.ID].Access != "identity" || b.paired()[a.me.ID].Access != "identity" {
		t.Fatal("failed to discover same owner")
	}
	r, _ := http.NewRequest("GET", b.probeAddr+"/api/list", nil)
	r.Header.Set("X-Tofo-Peer", "1")
	res, err := a.client(b.me).Do(r)
	must(err)
	defer res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("automatic connection must not grant file access")
	}
}

func TestA7OfflineRevocation(t *testing.T) {
	master, owner := newKey()
	makeNode := func() *engine {
		e := runNode(t, options{Home: t.TempDir(), Dir: t.TempDir(), Alias: "Share"})
		n := e.n
		k, pub := newKey()
		n.acl.Lock()
		defer n.acl.Unlock()
		n.acl.Admin = owner
		n.acl.Binding = &binding{owner, pub, signed(master, "tofo-terminal-v1:"+pub), signed(k, "tofo-node-v2:"+n.me.ID)}
		return e
	}
	origin, one, two := makeNode(), makeNode(), makeNode()
	source := origin.n
	id := token()
	userRoot, user := newKey()
	term, terminal := newKey()
	cert := signed(userRoot, "tofo-terminal-v1:"+terminal)
	a := source.acl
	a.Lock()
	s := newRoom("Family", visit{Account: owner, Name: "Host"})
	s.add(user, "Lucy")
	epoch := s.Epoch[user]
	a.Rooms[id] = s
	a.Unlock()
	for _, e := range []*engine{one, two} {
		n := e.n
		n.discoverNode(peer{ID: source.me.ID, Addr: source.probeAddr})
		if !n.offerTo(n.ctx, peer{ID: source.me.ID, Addr: source.probeAddr}, "", id, "Shh") {
			t.Fatal("cannot join")
		}
		n.acl.Lock()
		local := n.acl.Rooms[id]
		local.Members[user].Grants[n.store.resource] = "read"
		local.Defaults = map[string]string{n.store.resource: "deny"}
		local.Detached = false
		n.acl.Unlock()
		a.Lock()
		if s.Participants == nil {
			s.Participants = map[string]bool{}
		}
		s.Participants[n.me.ID] = true
		s.Version++
		a.Unlock()
	}
	x, y := one.n, two.n
	for _, n := range []*node{x, y} {
		if !n.pullSpace(n.ctx, id, source.me.ID, false) {
			t.Fatal("no replica")
		}
	}
	until := time.Now().Unix() + 600
	sig := signed(term, "tofo-personal-v1:"+x.me.ID+":"+y.me.ID+":"+strconv.FormatInt(until, 10)+":"+id+":"+epoch)
	d := delegation{user, terminal, cert, sig, x.me.ID, y.me.ID, until, id, epoch}
	enc, _ := json.Marshal(d)
	hit := func() int {
		req, _ := http.NewRequest("GET", y.probeAddr+"/api/list", nil)
		req.Header.Set("X-Tofo-Account", base64.RawURLEncoding.EncodeToString(enc))
		req.Header.Set("X-Tofo-Peer", "1")
		res, err := x.client(y.me).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	// Isolate the origin, but keep both resource nodes online.
	origin.https.Close()
	if hit() != 200 {
		t.Fatal("valid offline grant denied")
	}
	a.Lock()
	delete(s.Members, user)
	delete(s.Epoch, user)
	s.Version++
	a.Unlock()
	if y.pullSpace(y.ctx, id, source.me.ID, false) {
		t.Fatal("unexpected connection")
	}
	if hit() != 200 {
		t.Fatal("unexpected loss of unexpired lease")
	}
	// Restore connectivity with the original TLS identity and updated policy.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	srv := &http.Server{Handler: source.route(""), TLSConfig: origin.https.TLSConfig.Clone()}
	go srv.ServeTLS(ln, "", "")
	defer srv.Close()
	y.mu.Lock()
	p := y.cfg.Peers[source.me.ID]
	p.Addr = "https://" + ln.Addr().String()
	y.cfg.Peers[p.ID] = p
	y.mu.Unlock()
	if !y.pullSpace(y.ctx, id, source.me.ID, false) || hit() != 403 {
		t.Fatal("stale access after sync")
	}
	a.Lock()
	s.add(user, "Lucy")
	s.Version++
	a.Unlock()
	if !y.pullSpace(y.ctx, id, source.me.ID, false) || hit() != 403 {
		t.Fatal("stale proof revived")
	}
	y.acl.Lock()
	defer y.acl.Unlock()
	if len(y.acl.Rooms[id].Members[user].Grants) != 0 {
		t.Fatal("stale grant revived")
	}
}

func TestA5ExpiredInviteAndNoBind(t *testing.T) {
	e := runNode(t, options{Home: t.TempDir()})
	n := e.n
	root, user := newKey()
	priv, pub := newKey()
	sid := token()
	a := n.acl
	a.Lock()
	s := newRoom("Demo", visit{Account: "host", Name: "Host"})
	s.Invite = token()
	s.Until = time.Now().Unix() - 1
	a.Rooms[sid] = s
	a.Unlock()
	local := e.local
	n.mu.Lock()
	n.sessions["local"] = session{true, time.Now().Add(time.Minute)}
	n.mu.Unlock()
	signin := func(code string) int {
		nonce := token()
		a.Lock()
		a.challenges[nonce] = time.Now().Unix() + 60
		a.Unlock()
		body, _ := json.Marshal(accountInput{Name: "Lucy", Account: user, Terminal: pub, Nonce: nonce, Bind: "no", Code: code, Cert: signed(root, "tofo-terminal-v1:"+pub), Proof: signed(priv, "tofo-login-v1:"+n.me.ID+":"+nonce)})
		r := httptest.NewRequest("POST", "/api/account-authenticate", strings.NewReader(string(body)))
		r.AddCookie(&http.Cookie{Name: cookie(local), Value: "local"})
		w := httptest.NewRecorder()
		n.account(w, r, "authenticate", local)
		return w.Code
	}
	if signin(s.Invite) != 400 || signin("") != 200 || a.bound() {
		t.Fatal("expired invitation accepted or node ownership changed")
	}
}

func TestA4RemotePolicy(t *testing.T) {
	root, user := newKey()
	priv, pub := newKey()
	cert := signed(root, "tofo-terminal-v1:"+pub)
	setup := func() *node {
		n := runNode(t, options{Home: t.TempDir(), Dir: t.TempDir()}).n
		n.acl.Lock()
		n.acl.Admin = user
		n.acl.Binding = &binding{user, pub, cert, signed(priv, "tofo-node-v2:"+n.me.ID)}
		n.acl.Unlock()
		return n
	}
	x, y := setup(), setup()
	x.observe(peer{ID: y.me.ID, Addr: y.probeAddr}, discoveryTag(user, time.Now().Unix()/300))
	id := token()
	a := x.acl
	v := visit{Account: user, Name: "Shh", Terminal: pub}
	a.Lock()
	a.Rooms[id] = newRoom("Family", v)
	a.Unlock()
	send := func(action, nonce string, status int) remoteCatalog {
		cmd := editPayload{Node: x.me.ID, Target: y.me.ID, Space: id, Resource: y.store.resource, Mode: "read", Action: action, Nonce: nonce}
		raw, _ := json.Marshal(cmd)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/account-remote", nil)
		a.Lock()
		x.editVia(w, r, v, accountInput{Code: string(raw), Proof: signed(priv, "tofo-edit-v2:"+string(raw)), Cert: cert})
		a.Unlock()
		if w.Code != status {
			t.Fatalf("remote edit %s: %d %s", action, w.Code, w.Body)
		}
		var out remoteCatalog
		if status == 200 {
			must(json.Unmarshal(w.Body.Bytes(), &out))
		}
		return out
	}
	list := send("list", "", 200)
	updated := send("associate", list.Nonce, 200)
	if updated.Defaults[y.store.resource] != "read" {
		t.Fatal("remote policy missing")
	}
	send("associate", list.Nonce, 400)
	detached := send("detach", updated.Nonce, 200)
	if len(detached.Defaults) > 0 {
		t.Fatal("failed to unlink")
	}
}
