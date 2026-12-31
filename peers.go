package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

func validAccess(a string) bool { return a == "read" || a == "write" || a == "quick" }

type pairing struct {
	Peer peer
	Key  string
	Port string
}

func (n *node) knock(w http.ResponseWriter, r *http.Request, id, ip string) {
	var msg pairing
	if !decode(w, r, &msg) {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if id == n.me.ID || !time.Now().Before(n.invites[msg.Key]) || len(msg.Peer.Name) > 100 || msg.Peer.Name == "" {
		denied(w)
		return
	}
	addr := "https://" + net.JoinHostPort(ip, msg.Port)
	if !validURL(addr) {
		bad(w, "无效回连地址")
		return
	}
	delete(n.invites, msg.Key)
	n.pending[id] = request{peer{id, msg.Peer.Name, addr, "", msg.Peer.Mobile}, time.Now().Add(5 * time.Minute)}
	reply(w, n.me)
}
func (n *node) manage(w http.ResponseWriter, r *http.Request, op string) bool {
	switch op {
	case "invite", "pair", "approve", "reject", "remove", "permission", "address", "group":
	default:
		return false
	}
	var data struct{ ID, Access, Value, Addr string }
	if !decode(w, r, &data) {
		return true
	}
	if op == "pair" {
		n.mu.Lock()
		validAddr := slices.Contains(n.urls, data.Addr)
		n.mu.Unlock()
		u, e := url.Parse(strings.TrimSpace(data.Value))
		if e != nil || !strings.HasPrefix(u.Fragment, "pair=") || !validAddr || !validAccess(data.Access) {
			bad(w, "邀请内容或权限不正确")
			return true
		}
		pin, secret, ok := strings.Cut(strings.TrimPrefix(u.Fragment, "pair="), ".")
		addr := "https://" + u.Host
		if !ok || u.Scheme != "https" || !validURL(addr) || len(pin) != 64 || pin == n.me.ID {
			bad(w, "请粘贴另一台设备的完整邀请")
			return true
		}
		local, _ := url.Parse(data.Addr)
		p := peer{ID: pin, Addr: addr}
		buf, _ := json.Marshal(pairing{n.me, secret, local.Port()})
		req, _ := http.NewRequestWithContext(r.Context(), "POST", addr+"/api/knock", bytes.NewReader(buf))
		req.Header.Set("X-Tofo-Peer", "1")
		req.Header.Set("X-Tofo", "1")
		res, err := n.client(p).Do(req)
		if err != nil {
			bad(w, "连接失败，请核对邀请、热点隔离和防火墙")
			return true
		}
		defer res.Body.Close()
		var remote peer
		if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&remote) != nil || remote.ID != pin {
			bad(w, "邀请无效或已过期")
			return true
		}
		data.ID = pin
		n.mu.Lock()
		defer n.mu.Unlock()
		old := maps.Clone(n.cfg.Peers)
		n.cfg.Peers[pin] = peer{pin, remote.Name, addr, data.Access, remote.Mobile}
		if n.save() != nil {
			n.cfg.Peers = old
			bad(w, "无法保存配对")
			return true
		}
		reply(w, true)
		return true
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	old := identity{n.cfg.Group, maps.Clone(n.cfg.Peers)}
	p, exists := n.cfg.Peers[data.ID]
	switch op {
	case "invite":
		if !slices.Contains(n.urls, data.Addr) {
			bad(w, "请选择本机网络")
			return true
		}
		key := token()
		n.invites = map[string]time.Time{key: time.Now().Add(5 * time.Minute)}
		reply(w, data.Addr+"/#pair="+n.me.ID+"."+key)
		return true
	case "group":
		s := strings.TrimSpace(data.Value)
		if len(s) == 0 || len(s) > 80 {
			bad(w, "请检查组名长度")
			return true
		}
		n.cfg.Group = s
	case "approve":
		req, ok := n.pending[data.ID]
		if !ok || !validAccess(data.Access) || time.Now().After(req.Until) {
			bad(w, "申请已过期")
			return true
		}
		p = req.Peer
		p.Access = data.Access
		n.cfg.Peers[p.ID] = p
		delete(n.pending, data.ID)
	case "reject":
		delete(n.pending, data.ID)
	case "remove":
		if c := n.clients[data.ID]; c != nil {
			c.CloseIdleConnections()
			delete(n.clients, data.ID)
		}
		delete(n.pending, data.ID)
		delete(n.cfg.Peers, data.ID)
	case "permission":
		if !exists || !validAccess(data.Access) {
			bad(w, "权限无效")
			return true
		}
		p.Access = data.Access
		n.cfg.Peers[data.ID] = p
	case "address":
		if !exists || !validURL(data.Value) {
			bad(w, "请填写局域网 HTTPS 地址及端口")
			return true
		}
		p.Addr = data.Value
		n.cfg.Peers[p.ID] = p
	}
	if n.save() != nil {
		n.cfg = old
		bad(w, "配置保存失败")
		return true
	}
	if op == "remove" || op == "permission" && data.Access != "write" {
		for _, job := range n.tasks {
			if job.operator == data.ID {
				job.cancel()
			}
		}
	}
	reply(w, true)
	return true
}
func (n *node) fetch(ctx context.Context, id, path string) (*http.Response, error) {
	p, ok := n.get(id)
	if !ok {
		return nil, errors.New("两台设备还未直接配对")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", p.Addr+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Tofo-Peer", "1")
	res, err := n.client(p).Do(req)
	if err != nil {
		return nil, errors.New("连接来源设备失败")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("来源拒绝读取 (%d)", res.StatusCode)
	}
	return res, nil
}
