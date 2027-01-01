package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// A paired transport authenticates only its node. An account session additionally
// needs a terminal signature addressed to this specific destination and ingress.
type delegation struct {
	Account, Terminal, Cert, Proof, Source, Target string
	Until                                          int64
	Space, Epoch                                   string
}

func (d delegation) valid() bool {
	now := time.Now().Unix()
	msg := "tofo-personal-v1:" + d.Source + ":" + d.Target + ":" + strconv.FormatInt(d.Until, 10)
	if d.Space != "personal" {
		if len(d.Space) != 40 || d.Epoch == "" {
			return false
		}
		msg += ":" + d.Space + ":" + d.Epoch
	}
	return d.Until > now && d.Until <= now+43260 && verifyKey(d.Account, "tofo-terminal-v1:"+d.Terminal, d.Cert) && verifyKey(d.Terminal, msg, d.Proof)
}
func (n *node) recvPersonal(w http.ResponseWriter, r *http.Request, op, caller, encoded string) {
	raw, e := base64.RawURLEncoding.DecodeString(encoded)
	var d delegation
	if e != nil || len(raw) > 2048 || json.Unmarshal(raw, &d) != nil || d.Source != caller || d.Target != n.me.ID || !d.valid() {
		denied(w)
		return
	}
	a := n.acl
	a.Lock()
	s := a.Rooms[d.Space]
	if s == nil || s.Members[d.Account] == nil || s.Deleted || a.Revoked[d.Terminal] || d.Space == "personal" && a.Admin != d.Account || d.Space != "personal" && s.Epoch[d.Account] != d.Epoch {
		a.Unlock()
		denied(w)
		return
	}
	// This single request cannot establish a reusable browser session.
	a.Terminals[d.Terminal] = d.Account
	key := token()
	a.active[key] = visit{d.Account, d.Terminal, d.Space, "", d.Until}
	a.Unlock()
	defer func() { a.Lock(); delete(a.active, key); a.Unlock() }()
	r.Header.Del("Cookie")
	r.AddCookie(&http.Cookie{Name: cookie(""), Value: key})
	if !n.accountFile(w, r, op, "") {
		denied(w)
	}
}
func (n *node) paired() map[string]peer {
	n.mu.Lock()
	defer n.mu.Unlock()
	p := map[string]peer{}
	for id, v := range n.cfg.Peers {
		p[id] = v
	}
	return p
}
