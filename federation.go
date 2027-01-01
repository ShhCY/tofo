package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"
)

// Only a node whose owner is already a member can receive a roster.
// An address or a forwarded invite by itself is not evidence of membership.
type offer struct {
	Hello             hello
	Code, Name, Space string
}
type offerResult struct {
	Space, Name string
	Accepted    bool
	Version     int64
}

func (n *node) offer(w http.ResponseWriter, r *http.Request, id, host string) {
	var in offer
	if !decode(w, r, &in) {
		return
	}
	h := in.Hello
	b := h.Binding
	if !b.valid(id) || id == n.me.ID || len(h.Name) > 100 || len(in.Name) > 96 {
		denied(w)
		return
	}
	p := peer{id, h.Name, "https://" + net.JoinHostPort(host, h.Port), "identity", h.Mobile}
	if !validURL(p.Addr) {
		denied(w)
		return
	}
	a := n.acl
	a.Lock()
	defer a.Unlock()
	if a.Revoked[b.Terminal] || a.Migration {
		denied(w)
		return
	}
	old, _ := json.Marshal(a.registry)
	sid := in.Space
	if sid == "" {
		for k, s := range a.Rooms {
			if s.Source == "" && !s.Deleted && match(s.Invite, in.Code) && s.Until > time.Now().Unix() && (s.Recipient == "" || s.Recipient == b.Account) {
				sid = k
				s.Invite = ""
				if s.Members[b.Account] == nil {
					if s.Recipient != "" {
						s.add(b.Account, in.Name)
						s.Version++
					} else {
						s.Requests[b.Account] = in.Name
					}
				}
				break
			}
		}
	}
	s := a.Rooms[sid]
	if s == nil || s.Source != "" || s.Deleted || sid == "personal" || s.Members[b.Account] == nil && s.Requests[b.Account] == "" {
		denied(w)
		return
	}
	if s.Links == nil {
		s.Links = map[string]bool{}
	}
	if s.Members[b.Account] != nil && !s.Links[id] {
		s.Links[id] = true
		s.Version++
	}
	a.Owners[id] = b.Account
	n.mu.Lock()
	if n.cfg.Peers[id] != p {
		n.cfg.Peers[id] = p
		must(n.save())
	}
	n.mu.Unlock()
	if !a.save(old) {
		bad(w, "保存失败")
		return
	}
	reply(w, offerResult{sid, n.me.Name, s.Members[b.Account] != nil, s.Version})
}
func (n *node) offerTo(ctx context.Context, p peer, code, space, name string) bool {
	var out offerResult
	if !n.contact(ctx, p, "offer", offer{n.hello(), code, name, space}, &out) || len(out.Space) != 40 {
		return false
	}
	n.mu.Lock()
	p.Name = out.Name
	p.Access = "identity"
	n.cfg.Peers[p.ID] = p
	err := n.save()
	n.mu.Unlock()
	if err != nil {
		return false
	}
	a := n.acl
	a.Lock()
	old, _ := json.Marshal(a.registry)
	if a.Pending == nil {
		a.Pending = map[string]string{}
	}
	a.Pending[out.Space] = p.ID
	a.save(old)
	a.Unlock()
	if !out.Accepted {
		return true
	}
	return n.pullSpace(ctx, out.Space, p.ID, true)
}
func (n *node) remoteJoin(ctx context.Context, link, name string) bool {
	addr, tail, ok := strings.Cut(link, "/#join=")
	id, code, found := strings.Cut(tail, ".")
	if !ok || !found || len(id) != 64 || len(code) != 40 || !validURL(addr) || id == n.me.ID {
		return false
	}
	return n.offerTo(ctx, peer{ID: id, Addr: addr}, code, "", name)
}
func (n *node) ack(w http.ResponseWriter, r *http.Request, caller string) {
	var in struct {
		ID      string
		Version int64
		Active  bool
	}
	if !decode(w, r, &in) {
		return
	}
	a := n.acl
	a.Lock()
	defer a.Unlock()
	s := a.Rooms[in.ID]
	if s == nil || !s.Links[caller] || in.Version > s.Version {
		denied(w)
		return
	}
	if s.Ack == nil {
		s.Ack = map[string]int64{}
	}
	if s.Participants == nil {
		s.Participants = map[string]bool{}
	}
	if s.Ack[caller] != in.Version || s.Participants[caller] != in.Active {
		old, _ := json.Marshal(a.registry)
		if s.Participants[caller] != in.Active {
			s.Version++
		}
		s.Participants[caller] = in.Active
		s.Ack[caller] = in.Version
		a.save(old)
	}
	reply(w, true)
}
