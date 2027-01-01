package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web/dist
var assets embed.FS

type peer struct {
	ID, Name, Addr, Access string
	Mobile                 bool
}
type request struct {
	Peer  peer
	Until time.Time
}
type identity struct {
	Group string
	Peers map[string]peer
}
type node struct {
	deposit               string
	depositUntil          time.Time
	acl                   *accessDB
	ctx                   context.Context
	jobs                  sync.WaitGroup
	instance, sessionFile string
	probeAddr             string
	lastRequest           atomic.Int64
	videos                videoCache
	clients               map[string]*http.Client
	mu                    sync.Mutex
	me                    peer
	cert                  tls.Certificate
	cfg                   identity
	home, owner, guest    string
	sessions              map[string]session
	invites               map[string]time.Time
	pending               map[string]request
	store                 *disk
	tasks                 map[string]*task
	tickets               map[string]ticket
	urls                  []string
}
type session struct {
	owner  bool
	expiry time.Time
}

func token() string                  { b := make([]byte, 20); rand.Read(b); return hex.EncodeToString(b) }
func match(a, b string) bool         { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func fingerprint(cert []byte) string { h := sha256.Sum256(cert); return hex.EncodeToString(h[:]) }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func writeAtomic(file string, b []byte) error {
	tmp, e := os.CreateTemp(filepath.Dir(file), ".tofo-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	c := tmp.Close()
	if e != nil {
		return e
	}
	if c != nil {
		return c
	}
	return os.Rename(tmp.Name(), file)
}
func readJSON(file string, out any) {
	b, e := os.ReadFile(file)
	if errors.Is(e, fs.ErrNotExist) {
		return
	}
	must(e)
	must(json.Unmarshal(b, out))
}
func persist(file string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return writeAtomic(file, b)
}
func certificate(file string, ips []net.IP) tls.Certificate {
	if _, e := os.Stat(file); errors.Is(e, fs.ErrNotExist) {
		key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		must(e)
		t := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "Tofo"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(10, 0, 0), DNSNames: []string{"localhost"}, IPAddresses: ips, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
		der, e := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
		must(e)
		pk, e := x509.MarshalECPrivateKey(key)
		must(e)
		must(writeAtomic(file, append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: pk})...)))
	}
	c, e := tls.LoadX509KeyPair(file, file)
	must(e)
	return c
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func bad(w http.ResponseWriter, s string) { http.Error(w, s, 400) }
func denied(w http.ResponseWriter)        { http.Error(w, "未授权或只读", 403) }
func lan(ip net.IP) bool {
	return ip.To4() != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.To4()[0] == 100 && ip.To4()[1]&192 == 64)
}
func addresses() []net.IP {
	ips := []net.IP{}
	a, _ := net.InterfaceAddrs()
	for _, item := range a {
		ip, _, _ := net.ParseCIDR(item.String())
		if lan(ip) && !ip.IsLoopback() {
			ips = append(ips, ip)
		}
	}
	return append(ips, net.IPv4(127, 0, 0, 1))
}
func main() {
	base, _ := os.UserConfigDir()
	home := flag.String("home", filepath.Join(base, "Tofo"), "私有配置目录")
	name := flag.String("name", "", "设备名称")
	mounts := flag.String("mounts", "", "原生端共享目录列表")
	root := flag.String("dir", "", "用户选择的目录")
	alias := flag.String("alias", "共享文件", "共享名称")
	quick := flag.String("quick", "", "快传目录")
	ro := flag.Bool("ro", false, "共享目录只读")
	localPort := flag.Int("local-port", 8444, "本机管理端口")
	port := flag.Int("port", 8443, "局域网端口")
	bind := flag.String("bind", "0.0.0.0", "监听地址")
	extra := flag.String("ips", "", "平台提供的网络地址")
	watch := flag.Bool("watch", false, "跟随启动窗口退出")
	flag.Parse()
	if *watch {
		go func() { io.Copy(io.Discard, os.Stdin); os.Exit(0) }()
	}
	if runtime.GOOS == "windows" && len(os.Args) == 1 {
		launch()
		return
	}
	if *port == 0 && *localPort == 8444 {
		*localPort = 0
	}
	e, err := startEngine(options{Home: *home, Name: *name, Mounts: *mounts, Dir: *root, Alias: *alias, Quick: *quick, ReadOnly: *ro, Port: *port, LocalPort: *localPort, Bind: *bind, IPs: *extra})
	if err != nil {
		log.Fatal(err)
	}
	info := e.info()
	fmt.Printf("LOCAL %s\nLAN %s\nREAD %s\nID %s\n", info.Local, info.LAN, info.Read, e.n.me.ID)
	if err := <-e.failed; err != nil {
		log.Fatal(err)
	}
}
func (n *node) route(local string) http.Handler {
	sub, _ := fs.Sub(assets, "web/dist")
	ui := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if local != "" && r.Host != local || !lan(net.ParseIP(host)) {
			denied(w)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			switch filepath.Ext(r.URL.Path) {
			case ".js", ".mjs":
				h.Set("Content-Type", "text/javascript; charset=utf-8")
			case ".css":
				h.Set("Content-Type", "text/css; charset=utf-8")
			}
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				h.Set("Cache-Control", "private, max-age=31536000, immutable")
			}
			ui.ServeHTTP(w, r)
			return
		}
		op := strings.TrimPrefix(r.URL.Path, "/api/")
		if op == "health" && local != "" && r.Method == "GET" {
			ctx, cancel := context.WithTimeout(r.Context(), 2500*time.Millisecond)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", n.probeAddr+"/api/state", nil)
			res, err := n.client(n.me).Do(req)
			if err != nil {
				http.Error(w, "LAN", 503)
				return
			}
			res.Body.Close()
			if res.StatusCode != 401 {
				http.Error(w, "HTTPS", 503)
				return
			}
			n.acl.Lock()
			w.Header().Set("X-Tofo-Pending", fmt.Sprint(n.pendingAccessLocked()))
			n.acl.Unlock()
			w.Header().Set("X-Last-Access", fmt.Sprint(n.lastRequest.Load()))
			w.WriteHeader(204)
			return
		}
		post := r.Method == "POST"
		if !post && r.Method != "GET" || post && r.Header.Get("X-Tofo") != "1" {
			denied(w)
			return
		}
		viewer := r.Header.Get("Origin")
		if viewer != "" {
			scheme := "https"
			if local != "" {
				scheme = "http"
			}
			if viewer != scheme+"://"+r.Host {
				denied(w)
				return
			}
		}
		q := r.URL.Query()
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			denied(w)
			return
		}
		if op == "receive" || op == "deposit" {
			n.inbox(w, r, op, local)
			return
		}
		if strings.HasPrefix(op, "check-") {
			n.check(w, r, op, local)
			return
		}
		if strings.HasPrefix(op, "door-") {
			n.doorAPI(w, r, op, local)
			return
		}
		if strings.HasPrefix(op, "enroll-") {
			n.enroll(w, r, op, local)
			return
		}
		if strings.HasPrefix(op, "account-") {
			n.account(w, r, strings.TrimPrefix(op, "account-"), local)
			return
		}
		if op != "login" && n.accountFile(w, r, op, local) {
			return
		}
		if op == "login" && post {
			var data struct{ Secret string }
			if !decode(w, r, &data) {
				return
			}
			own := local != "" && match(data.Secret, n.owner)
			if !own && (n.acl.bound() || !match(data.Secret, n.guest)) {
				http.Error(w, "口令无效", 401)
				return
			}
			key := token()
			n.mu.Lock()
			for k, s := range n.sessions {
				if time.Now().After(s.expiry) {
					delete(n.sessions, k)
				}
			}
			n.sessions[key] = session{own, time.Now().Add(12 * time.Hour)}
			if own {
				n.rememberOwners()
			}
			n.mu.Unlock()
			http.SetCookie(w, &http.Cookie{Name: cookie(local), Value: key, Path: "/", HttpOnly: true, Secure: local == "", SameSite: http.SameSiteStrictMode})
			reply(w, true)
			return
		}
		var caller, access string
		own := false
		if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 && r.Header.Get("X-Tofo-Peer") == "1" {
			caller = fingerprint(r.TLS.PeerCertificates[0].Raw)
			if op == "remote-edit" && post {
				n.remoteAPI(w, r, caller)
				return
			}
			if op == "offer" && post {
				n.offer(w, r, caller, host)
				return
			}
			if op == "ack" && post {
				n.ack(w, r, caller)
				return
			}
			if op == "handshake" && post {
				n.handshake(w, r, caller, host)
				return
			}
			if op == "knock" && post {
				n.knock(w, r, caller, host)
				return
			}
			p, ok := n.get(caller)
			if !ok {
				denied(w)
				return
			}
			if op == "verify-node" && post {
				reply(w, true)
				return
			}
			if op == "roster" && !post {
				n.roster(w, r, caller)
				return
			}
			if proof := r.Header.Get("X-Tofo-Account"); proof != "" {
				n.recvPersonal(w, r, op, caller, proof)
				return
			}
			if n.acl.bound() || p.Access == "identity" {
				denied(w)
				return
			}
			access = p.Access
		} else {
			c, e := r.Cookie(cookie(local))
			if e != nil || len(c.Value) != 40 {
				http.Error(w, "请登录", 401)
				return
			}
			n.mu.Lock()
			s := n.sessions[c.Value]
			if local != "" && s.expiry.IsZero() {
				s = n.sessions["sha256:"+fingerprint([]byte(c.Value))]
			}
			if op == "logout" && post {
				delete(n.sessions, c.Value)
				if local != "" && s.owner {
					delete(n.sessions, "sha256:"+fingerprint([]byte(c.Value)))
					n.rememberOwners()
				}
			}
			n.mu.Unlock()
			if time.Now().After(s.expiry) {
				http.Error(w, "请重新登录", 401)
				return
			}
			if op == "logout" && post {
				reply(w, true)
				return
			}
			own = s.owner && local != ""
			if !own && n.acl.bound() {
				denied(w)
				return
			}
			access = "read"
			if own {
				access = "write"
			}
			if op == "state" {
				n.state(w, own)
				return
			}
			if own && post && n.manage(w, r, op) {
				return
			}
			if id := q.Get("node"); id != "" && id != n.me.ID {
				if !own {
					denied(w)
					return
				}
				p, ok := n.get(id)
				if !ok {
					bad(w, "设备已移除")
					return
				}
				if op == "compat" && !post && runtime.GOOS != "android" {
					n.compatible(w, r, &p)
					return
				}
				n.forward(w, r, p)
				return
			}
		}
		if local == "" {
			n.lastRequest.Store(time.Now().UnixMilli())
		}
		if op == "task" && !own && caller == "" {
			reply(w, []task{})
			return
		}
		if op == "info" {
			reply(w, n.info(access))
			return
		}
		if !own && (op == "drop" || op == "withdraw" || op == "publish") {
			denied(w)
			return
		}
		if caller == "" {
			caller = n.me.ID
		}
		if op == "stream" && !post && caller != n.me.ID {
			n.sendCopy(w, r, caller)
			return
		}
		if op == "task" && !post {
			n.taskList(w, caller)
			return
		}
		if post && access != "write" && !(op == "grant" && (access == "read" || strings.HasPrefix(q.Get("path"), "@/")) && caller != n.me.ID) {
			denied(w)
			return
		}
		if post && n.transfer(w, r, op, caller) {
			return
		}
		if access == "quick" && !(op == "quick" || ((op == "file" || op == "thumb" || op == "poster" || op == "compat") && strings.HasPrefix(q.Get("path"), "@/"))) {
			denied(w)
			return
		}
		if !post && op == "poster" {
			n.poster(w, r)
			return
		}
		if !post && op == "compat" {
			n.compatible(w, r, nil)
			return
		}
		n.store.routeDisk(w, r, op, own || caller != n.me.ID && access == "write")
	})
}
func cookie(local string) string {
	if local == "" {
		return "__Host-tofo"
	}
	return "tofo-" + strings.Split(local, ":")[1]
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(v) != nil {
		bad(w, "无效请求")
		return false
	}
	return true
}
func (n *node) info(access string) any {
	roots, canWrite := n.store.describe(access)
	return map[string]any{"Mounts": roots, "Me": n.me, "Access": access, "Alias": n.store.alias, "Shared": len(roots) > 0 || n.store.root != nil && access != "quick", "Writable": canWrite || n.store.root != nil && !n.store.ro && access == "write", "Capacity": capacity(n.store.base)}
}
func (n *node) state(w http.ResponseWriter, own bool) {
	bound := n.acl.bound()
	n.mu.Lock()
	defer n.mu.Unlock()
	v := map[string]any{"Owner": own, "Me": n.me, "Instance": n.instance}
	if own {
		for k, p := range n.pending {
			if time.Now().After(p.Until) {
				delete(n.pending, k)
			}
		}
		v["Pending"] = n.pending
		v["Peers"] = n.cfg.Peers
		v["Group"] = n.cfg.Group
		v["URLs"] = n.urls
		if !bound {
			v["Guest"] = n.guest
		}
	}
	reply(w, v)
}
func (n *node) get(id string) (peer, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	p, ok := n.cfg.Peers[id]
	return p, ok
}
func (n *node) save() error { return persist(filepath.Join(n.home, "group.json"), n.cfg) }
func validURL(addr string) bool {
	u, e := url.Parse(addr)
	if e != nil {
		return false
	}
	return u.Scheme == "https" && u.User == nil && u.Port() != "" && lan(net.ParseIP(u.Hostname())) && addr == "https://"+u.Host
}
func (n *node) client(p peer) *http.Client {
	n.mu.Lock()
	defer n.mu.Unlock()
	if c := n.clients[p.ID]; c != nil {
		return c
	}
	// Peer identity is pinned out of band via a one-time invitation, independent of DHCP.
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{n.cert}, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) == 0 || !match(p.ID, fingerprint(s.PeerCertificates[0].Raw)) {
			return errors.New("设备身份不匹配")
		}
		return nil
	}}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 8, MaxIdleConns: 12, DisableCompression: true, TLSClientConfig: cfg, DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext, TLSHandshakeTimeout: 6 * time.Second, ResponseHeaderTimeout: 45 * time.Second}}
	if _, ok := n.cfg.Peers[p.ID]; ok || p.ID == n.me.ID {
		if n.clients == nil {
			n.clients = map[string]*http.Client{}
		}
		n.clients[p.ID] = client
	}
	return client
}
func (n *node) forward(w http.ResponseWriter, r *http.Request, p peer) { n.forwardWith(w, r, p, "") }
func (n *node) forwardWith(w http.ResponseWriter, r *http.Request, p peer, proof string) {
	q := r.URL.Query()
	if r.URL.Path != "/api/compat" {
		q.Del("node")
	}
	req, e := http.NewRequestWithContext(r.Context(), r.Method, p.Addr+r.URL.Path+"?"+q.Encode(), r.Body)
	if e != nil {
		bad(w, "无效设备")
		return
	}
	req.ContentLength = r.ContentLength
	if proof != "" {
		req.Header.Set("X-Tofo-Account", proof)
	}
	req.Header.Set("X-Tofo-Peer", "1")
	req.Header.Set("X-Tofo", "1")
	if r.Header.Get("Range") != "" {
		req.Header.Set("Range", r.Header.Get("Range"))
	}
	res, e := n.client(p).Do(req)
	if e != nil {
		http.Error(w, "连接失败，请检查网络或更新设备地址", 502)
		return
	}
	defer res.Body.Close()
	for _, k := range []string{"Content-Length", "Content-Range", "Content-Disposition", "Content-Type", "Accept-Ranges"} {
		if v := res.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}

func (n *node) updateAddresses(line, bind, port string) {
	urls := []string{}
	for _, addr := range strings.Split(line, ",") {
		ip := net.ParseIP(addr)
		if lan(ip) && !ip.IsLoopback() && (bind == "0.0.0.0" || bind == addr) {
			urls = append(urls, "https://"+net.JoinHostPort(addr, port))
		}
	}
	if len(urls) == 0 {
		urls = append(urls, "https://127.0.0.1:"+port)
	}
	n.mu.Lock()
	if strings.Join(n.urls, ",") == strings.Join(urls, ",") {
		n.mu.Unlock()
		return
	}
	n.urls = urls
	for _, client := range n.clients {
		client.CloseIdleConnections()
	}
	n.mu.Unlock()
	if runtime.GOOS == "windows" {
		fmt.Println("LAN " + strings.Join(urls, ","))
	}
}
