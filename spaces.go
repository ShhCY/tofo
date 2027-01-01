package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// A node explicitly publishes membership to a paired replica. The signed
// snapshot never carries paths, local grants, pending requests or invite codes.
type snapshot struct {
	Peers                    map[string]peer
	Owners                   map[string]string
	Deleted                  bool
	ID, Name, Target, Issuer string
	Version, Expires         int64
	Members                  map[string]string
	Epoch                    map[string]string
	Revoked                  []string
}
type envelope struct{ Payload, Signature []byte }

func (n *node) roster(w http.ResponseWriter, r *http.Request, caller string) {
	a := n.acl
	a.Lock()
	defer a.Unlock()
	id := r.URL.Query().Get("space")
	s := a.Rooms[id]
	if s == nil || id == "personal" || s.Source != "" || !s.Links[caller] {
		denied(w)
		return
	}
	message := snapshot{ID: id, Name: s.Name, Target: caller, Issuer: n.me.ID, Version: s.Version, Expires: time.Now().Add(30 * 24 * time.Hour).Unix(), Members: map[string]string{}, Epoch: s.Epoch}
	message.Deleted = s.Deleted || s.Blocked[caller] || a.Owners[caller] != "" && s.Members[a.Owners[caller]] == nil
	message.Peers = map[string]peer{}
	message.Owners = map[string]string{n.me.ID: a.Admin}
	for pid := range s.Links {
		if p, ok := n.get(pid); ok && s.Participants[pid] && !s.Blocked[pid] && pid != caller && s.Members[a.Owners[pid]] != nil {
			message.Peers[pid] = p
			message.Owners[pid] = a.Owners[pid]
		}
	}
	for k, m := range s.Members {
		message.Members[k] = m.Name
	}
	for term := range a.Revoked {
		if s.Members[a.Terminals[term]] != nil {
			message.Revoked = append(message.Revoked, term)
		}
	}
	if message.Deleted {
		message.Members = nil
		message.Peers = nil
		message.Epoch = nil
	}
	b, _ := json.Marshal(message)
	h := sha256.Sum256(append([]byte("tofo-space-v1:"), b...))
	sig, e := ecdsa.SignASN1(rand.Reader, n.cert.PrivateKey.(*ecdsa.PrivateKey), h[:])
	if e != nil {
		denied(w)
		return
	}
	reply(w, envelope{b, sig})
}
func (n *node) pullSpace(ctx context.Context, id, source string, join bool) bool {
	p, ok := n.get(source)
	if !ok || len(id) != 40 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", p.Addr+"/api/roster?space="+id, nil)
	if e != nil {
		return false
	}
	req.Header.Set("X-Tofo-Peer", "1")
	res, e := n.client(p).Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	var env envelope
	var m snapshot
	if res.StatusCode != 200 || res.TLS == nil || len(res.TLS.PeerCertificates) == 0 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&env) != nil {
		return false
	}
	pub, ok := res.TLS.PeerCertificates[0].PublicKey.(*ecdsa.PublicKey)
	h := sha256.Sum256(append([]byte("tofo-space-v1:"), env.Payload...))
	if !ok || !ecdsa.VerifyASN1(pub, h[:], env.Signature) || json.Unmarshal(env.Payload, &m) != nil || m.ID != id || m.Issuer != source || m.Target != n.me.ID || m.Expires <= time.Now().Unix() || m.Expires > time.Now().Add(31*24*time.Hour).Unix() {
		return false
	}
	a := n.acl
	a.Lock()
	defer a.Unlock()
	s := a.Rooms[id]
	if s == nil && !join || s != nil && (s.Source != source || s.Version > m.Version) {
		return false
	}
	if join && m.Members[a.Admin] == "" {
		return false
	}
	delete(a.Pending, id)
	if s != nil && m.Version == s.Version && s.ValidUntil > time.Now().Add(29*24*time.Hour).Unix() {
		return true
	}
	old, _ := json.Marshal(a.registry)
	if s == nil {
		s = &room{Source: source, Detached: true}
		a.Rooms[id] = s
	}
	next := map[string]*membership{}
	for k, name := range m.Members {
		if m.Epoch[k] == "" {
			continue
		}
		x := s.Members[k]
		if x == nil || m.Epoch[k] != s.Epoch[k] {
			x = &membership{name, map[string]string{}}
		}
		next[k] = x
	}
	for idMember := range s.Members {
		if next[idMember] == nil || s.Epoch[idMember] != m.Epoch[idMember] {
			if idMember == a.Admin {
				s.Defaults = nil
				s.Detached = true
				for _, m := range next {
					m.Grants = map[string]string{}
				}
				a.stopAccess(id, "", "")
			} else {
				a.stopAccess(id, idMember, "")
			}
		}
	}
	for k, v := range a.active {
		if v.Space == id && (next[v.Account] == nil || s.Epoch[v.Account] != m.Epoch[v.Account]) {
			delete(a.active, k)
		}
	}
	for _, t := range m.Revoked {
		if t != "" {
			a.stopAccess("", "", t)
			a.Revoked[t] = true
		}
	}
	s.Deleted = m.Deleted
	s.PeerOwners = m.Owners
	s.Links = map[string]bool{source: true}
	for pid, p := range m.Peers {
		if pid != n.me.ID && pid == p.ID && len(pid) == 64 && validURL(p.Addr) {
			n.mu.Lock()
			if _, ok := n.cfg.Peers[pid]; !ok {
				p.Access = "identity"
				n.cfg.Peers[pid] = p
				n.save()
			}
			n.mu.Unlock()
			s.Links[pid] = true
		}
	}
	s.Name, s.Members, s.Epoch, s.Version, s.ValidUntil = m.Name, next, m.Epoch, m.Version, m.Expires
	return a.save(old)
}
func (n *node) syncSpaces() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		a := n.acl
		a.Lock()
		refs := map[string]string{}
		pending := map[string]string{}
		for id, src := range a.Pending {
			pending[id] = src
		}
		for id, s := range a.Rooms {
			if s.Source != "" {
				refs[id] = s.Source
			}
		}
		a.Unlock()
		for id, src := range pending {
			if p, ok := n.get(src); ok {
				n.offerTo(n.ctx, p, "", id, "")
			}
		}
		for id, src := range refs {
			if n.pullSpace(n.ctx, id, src, false) {
				a.Lock()
				s := a.Rooms[id]
				var msg map[string]any
				if s != nil {
					msg = map[string]any{"ID": id, "Version": s.Version, "Active": len(s.Defaults) > 0 && !s.Deleted}
				}
				a.Unlock()
				if p, ok := n.get(src); ok && msg != nil {
					var ok bool
					n.contact(n.ctx, p, "ack", msg, &ok)
				}
			}
		}
		select {
		case <-n.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
