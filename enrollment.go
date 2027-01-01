package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type binding struct{ Account, Terminal, Cert, Signature string }

func (b *binding) valid(node string) bool {
	return b != nil && verifyKey(b.Account, "tofo-terminal-v1:"+b.Terminal, b.Cert) && verifyKey(b.Terminal, "tofo-node-v2:"+node, b.Signature)
}

type enrollment struct {
	Pub, Secret, Answer string
	Until               int64
}
type enrollInput struct{ Code, Pub, Secret, Answer, Target string }

func (n *node) enroll(w http.ResponseWriter, r *http.Request, op, local string) {
	var in enrollInput
	if r.Method != "POST" || !decode(w, r, &in) {
		return
	}
	a := n.acl
	now := time.Now().Unix()
	a.Lock()
	defer a.Unlock()
	for id, x := range a.codes {
		if x.Until <= now {
			delete(a.codes, id)
		}
	}
	if op == "enroll-new" {
		if len(a.codes) >= 32 || len(in.Pub) != 87 {
			denied(w)
			return
		}
		code := digits()
		for a.codes[code] != nil {
			code = digits()
		}
		x := &enrollment{in.Pub, token(), "", now + 180}
		a.codes[code] = x
		reply(w, map[string]string{"Code": code, "Secret": x.Secret, "Target": n.me.ID})
		return
	}
	x := a.codes[in.Code]
	if op == "enroll-poll" {
		if x == nil || !match(in.Secret, x.Secret) {
			bad(w, "授权码已过期，请重新申请")
			return
		}
		if x.Answer != "" {
			delete(a.codes, in.Code)
		}
		reply(w, x.Answer)
		return
	}
	if op == "enroll-find" || op == "enroll-send" {
		c, e := r.Cookie(cookie(local))
		if e != nil {
			denied(w)
			return
		}
		v := a.active[c.Value]
		if v.Until <= now || a.Revoked[v.Terminal] || strings.HasPrefix(v.Account, "guest-") {
			denied(w)
			return
		}
		if in.Target != n.me.ID && (x == nil || in.Target != "") {
			peers := n.paired()
			for id, p := range a.nearby {
				peers[id] = p
			}
			a.Unlock()
			defer a.Lock()
			type result struct{ Pub, Target string }
			ch := make(chan result, len(peers))
			count := 0
			for id, p := range peers {
				if in.Target != "" && id != in.Target {
					continue
				}
				count++
				go func() { var res result; n.contact(r.Context(), p, "enroll-transfer", in, &res); ch <- res }()
			}
			for range count {
				if res := <-ch; res.Pub != "" {
					reply(w, res)
					return
				}
			}
			bad(w, "未找到授权请求，请确认两个节点在同一局域网并重试")
			return
		}
	} else if op != "enroll-transfer" || r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		denied(w)
		return
	}
	if x == nil || x.Answer != "" {
		denied(w)
		return
	}
	if in.Answer != "" {
		var auth struct{ Pub, Cert, Account string }
		if in.Target != n.me.ID || json.Unmarshal([]byte(in.Answer), &auth) != nil || auth.Pub != x.Pub || !verifyKey(auth.Account, "tofo-terminal-v1:"+x.Pub, auth.Cert) {
			denied(w)
			return
		}
		x.Answer = in.Answer
	}
	reply(w, map[string]string{"Pub": x.Pub, "Target": n.me.ID})
}
func (n *node) contact(ctx context.Context, p peer, op string, in, out any) bool {
	if !validURL(p.Addr) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body, _ := json.Marshal(in)
	req, e := http.NewRequestWithContext(ctx, "POST", p.Addr+"/api/"+op, bytes.NewReader(body))
	if e != nil {
		return false
	}
	req.Header.Set("X-Tofo", "1")
	req.Header.Set("X-Tofo-Peer", "1")
	res, e := n.client(p).Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(out) == nil
}

type hello struct {
	Binding    *binding
	Name, Port string
	Mobile     bool
}

func (n *node) hello() hello {
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(n.probeAddr, "https://"))
	a := n.acl
	a.Lock()
	defer a.Unlock()
	return hello{a.Binding, n.me.Name, port, n.me.Mobile}
}
func (n *node) acceptBinding(p peer, b *binding) bool {
	a := n.acl
	a.Lock()
	defer a.Unlock()
	if !b.valid(p.ID) || a.Admin != b.Account || a.Revoked[b.Terminal] || a.Migration || !validURL(p.Addr) || p.ID == n.me.ID {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	p.Access = "identity"
	if a.Owners[p.ID] != b.Account {
		old, _ := json.Marshal(a.registry)
		a.Owners[p.ID] = b.Account
		if !a.save(old) {
			return false
		}
	}
	if n.cfg.Peers[p.ID] == p {
		return true
	}
	n.cfg.Peers[p.ID] = p
	return n.save() == nil
}
func (n *node) handshake(w http.ResponseWriter, r *http.Request, id, host string) {
	var in hello
	if !decode(w, r, &in) {
		return
	}
	p := peer{id, in.Name, "https://" + net.JoinHostPort(host, in.Port), "", in.Mobile}
	if !n.acceptBinding(p, in.Binding) {
		denied(w)
		return
	}
	reply(w, n.hello())
}
func (n *node) observe(p peer, tag string) {
	a := n.acl
	a.Lock()
	if len(a.nearby) < 32 || a.nearby[p.ID].ID != "" {
		a.nearby[p.ID] = p
	}
	own := a.Admin
	a.Unlock()
	slot := time.Now().Unix() / 300
	for i := slot - 1; i <= slot+1 && own != ""; i++ {
		if discoveryTag(own, i) == tag {
			n.discoverNode(p)
			return
		}
	}
	if known, ok := n.get(p.ID); ok && known.Addr != p.Addr {
		var confirmed bool
		if n.contact(n.ctx, p, "verify-node", struct{}{}, &confirmed) && confirmed {
			n.mu.Lock()
			if n.cfg.Peers[p.ID] == known {
				known.Addr = p.Addr
				n.cfg.Peers[p.ID] = known
				n.save()
			}
			n.mu.Unlock()
		}
	}
}
func (n *node) discoverNode(p peer) {
	a := n.acl
	a.Lock()
	if len(a.nearby) < 32 || a.nearby[p.ID].ID != "" {
		a.nearby[p.ID] = p
	}
	a.Unlock()
	mine := n.hello()
	if mine.Binding == nil {
		return
	}
	var result hello
	if n.contact(n.ctx, p, "handshake", mine, &result) {
		p.Name = result.Name
		p.Mobile = result.Mobile
		n.acceptBinding(p, result.Binding)
	}
}
