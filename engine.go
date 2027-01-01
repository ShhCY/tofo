package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type options struct {
	Home, Name, Mounts, Dir, Alias, Quick, Bind, IPs string
	Port, LocalPort                                  int
	ReadOnly                                         bool
}
type engineInfo struct{ Local, LAN, Read string }
type engine struct {
	n                 *node
	bind, port, local string
	cancel            context.CancelFunc
	http, https       *http.Server
	failed            chan error
	once              sync.Once
	handlers          sync.WaitGroup
	gate              sync.Mutex
	closed            bool
}

func (e *engine) info() engineInfo {
	n := e.n
	n.mu.Lock()
	defer n.mu.Unlock()
	return engineInfo{"http://" + e.local + "/#owner=" + n.owner, strings.Join(n.urls, ","), n.guest}
}

// A startup error must never terminate the JVM hosting the shared library.
func startEngine(o options) (out *engine, err error) {
	var ln, local net.Listener
	var n *node
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("%v", failure)
		}
		if out == nil {
			if ln != nil {
				ln.Close()
			}
			if local != nil {
				local.Close()
			}
			if n != nil && n.store != nil {
				n.store.closeRoots()
				if n.acl != nil {
					n.acl.db.Close()
				}
			}
		}
	}()
	if o.Alias == "" {
		o.Alias = "共享文件"
	}
	if !component(o.Alias) || strings.HasPrefix(o.Alias, "@") {
		return nil, fmt.Errorf("目录别名无效")
	}
	if o.Name == "" {
		o.Name, _ = os.Hostname()
	}
	if o.Bind == "" {
		o.Bind = "0.0.0.0"
	}
	if o.Bind != "0.0.0.0" && !lan(net.ParseIP(o.Bind)) {
		return nil, fmt.Errorf("请选择本机局域网地址")
	}
	if o.LocalPort == o.Port && o.Port != 0 {
		return nil, fmt.Errorf("两个端口不能相同")
	}
	must(os.MkdirAll(o.Home, 0700))
	if o.Quick == "" {
		o.Quick = filepath.Join(o.Home, "Drop")
	}
	ips := addresses()
	if o.IPs != "" || runtime.GOOS == "android" {
		ips = nil
		for _, a := range strings.Split(o.IPs, ",") {
			if ip := net.ParseIP(a); lan(ip) && !ip.IsLoopback() {
				ips = append(ips, ip)
			}
		}
		ips = append(ips, net.IPv4(127, 0, 0, 1))
	}
	cert := certificate(filepath.Join(o.Home, "identity.pem"), ips)
	n = &node{home: o.Home, cert: cert, owner: token(), guest: token()[:16], instance: token(), sessions: map[string]session{}, invites: map[string]time.Time{}, pending: map[string]request{}, tasks: map[string]*task{}, tickets: map[string]ticket{}}
	n.acl = openAccess(n.home)
	n.store = openDisk(o.Dir, o.Alias, o.Quick, o.ReadOnly, o.Home)
	mountDisks(n.store, o.Mounts, o.Quick, o.Home)
	n.cfg = identity{"我的设备", map[string]peer{}}
	readJSON(filepath.Join(n.home, "group.json"), &n.cfg)
	n.preparePolicy(o.Mounts)
	n.me = peer{fingerprint(cert.Certificate[0]), o.Name, "", "write", runtime.GOOS == "android"}
	ln, err = net.Listen("tcp4", net.JoinHostPort(o.Bind, strconv.Itoa(o.Port)))
	if err != nil {
		return nil, fmt.Errorf("局域网监听失败 %w", err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	n.probeAddr = "https://" + net.JoinHostPort(o.Bind, port)
	if o.Bind == "0.0.0.0" {
		n.probeAddr = "https://127.0.0.1:" + port
	}
	for _, ip := range ips {
		if o.Bind == "0.0.0.0" || ip.String() == o.Bind {
			n.urls = append(n.urls, "https://"+net.JoinHostPort(ip.String(), port))
		}
	}
	if len(n.urls) > 1 && strings.HasPrefix(n.urls[len(n.urls)-1], "https://127.") {
		n.urls = n.urls[:len(n.urls)-1]
	}
	if len(n.urls) == 0 {
		return nil, fmt.Errorf("请选择本机局域网地址")
	}
	local, err = net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(o.LocalPort))
	if err != nil {
		return nil, fmt.Errorf("本机管理端口不可用 %w", err)
	}
	if o.LocalPort != 0 {
		n.loadOwners(o.LocalPort)
	}
	e := &engine{n: n, bind: o.Bind, port: port, local: local.Addr().String(), failed: make(chan error, 2)}
	n.ctx, e.cancel = context.WithCancel(context.Background())
	server := func(local string) *http.Server {
		handler := n.route(local)
		return &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			e.gate.Lock()
			if e.closed {
				e.gate.Unlock()
				http.Error(w, "服务关闭中", 503)
				return
			}
			e.handlers.Add(1)
			e.gate.Unlock()
			defer e.handlers.Done()
			handler.ServeHTTP(w, r)
		}), BaseContext: func(net.Listener) context.Context { return n.ctx }, ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 90 * time.Second}
	}
	e.http = server(e.local)
	e.https = server("")
	e.https.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequestClientCert}
	n.jobs.Go(func() { e.failed <- e.http.Serve(local) })
	n.jobs.Go(func() { e.failed <- e.https.ServeTLS(ln, "", "") })
	n.jobs.Go(n.syncSpaces)
	n.jobs.Go(func() { n.discover(o.Bind, port) })
	return e, nil
}
func (d *disk) closeRoots() {
	for _, m := range d.mounts {
		m.closeRoots()
	}
	if d.quick != nil {
		d.quick.Close()
	}
	if d.root != nil {
		d.root.Close()
	}
}
func (e *engine) stop() {
	e.once.Do(func() {
		e.gate.Lock()
		e.closed = true
		e.gate.Unlock()
		e.cancel()
		e.http.Close()
		e.https.Close()
		e.handlers.Wait()
		e.n.jobs.Wait()
		for _, c := range e.n.clients {
			c.CloseIdleConnections()
		}
		e.n.store.closeRoots()
		e.n.acl.db.Close()
	})
}

// Only loopback owner sessions survive a restart. Never persist a bearer
// cookie, the launch secret or a guest session. Keep the original deadline.
func (n *node) loadOwners(port int) {
	n.sessionFile = filepath.Join(n.home, fmt.Sprintf("local-%s-%d.json", n.me.ID, port))
	data, err := os.ReadFile(n.sessionFile)
	var entries map[string]time.Time
	if err != nil || json.Unmarshal(data, &entries) != nil {
		return
	}
	for h, t := range entries {
		if len(h) == 64 && time.Now().Before(t) && time.Until(t) <= 12*time.Hour {
			n.sessions["sha256:"+h] = session{true, t}
		}
	}
}
func (n *node) rememberOwners() {
	if n.sessionFile == "" {
		return
	}
	entries := map[string]time.Time{}
	for k, s := range n.sessions {
		if !s.owner || time.Now().After(s.expiry) {
			continue
		}
		h, ok := strings.CutPrefix(k, "sha256:")
		if !ok {
			h = fingerprint([]byte(k))
		}
		entries[h] = s.expiry
	}
	if len(entries) == 0 || persist(n.sessionFile, entries) != nil {
		os.Remove(n.sessionFile)
	}
}
