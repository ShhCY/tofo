package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// A relay for administration is restricted to the owner's own nodes.
// The receiving node checks a fresh terminal signature over one exact edit.
type editRequest struct{ Account, Terminal, Cert, Proof, Payload string }
type editPayload struct{ Node, Target, Space, Resource, Member, Mode, Action, Nonce string }
type remoteCatalog struct {
	Resources []map[string]any
	Defaults  map[string]string
	Grants    map[string]map[string]string
	Nonce     string
}

func (n *node) remoteAPI(w http.ResponseWriter, r *http.Request, caller string) {
	var cmd editRequest
	if !decode(w, r, &cmd) {
		return
	}
	var p editPayload
	if json.Unmarshal([]byte(cmd.Payload), &p) != nil || p.Node != caller || p.Target != n.me.ID || len(p.Space) != 40 {
		denied(w)
		return
	}
	a := n.acl
	a.Lock()
	defer a.Unlock()
	if a.Admin == "" || a.Admin != cmd.Account || a.Owners[caller] != a.Admin || a.Revoked[cmd.Terminal] || !verifyKey(cmd.Account, "tofo-terminal-v1:"+cmd.Terminal, cmd.Cert) || !verifyKey(cmd.Terminal, "tofo-edit-v2:"+cmd.Payload, cmd.Proof) {
		denied(w)
		return
	}
	now := time.Now().Unix()
	s := a.Rooms[p.Space]
	if p.Action != "list" {
		if a.challenges["edit:"+p.Nonce] <= now {
			denied(w)
			return
		}
		delete(a.challenges, "edit:"+p.Nonce)
		if !n.validResource(p.Resource, p.Mode) {
			denied(w)
			return
		}
		a.Unlock()
		ok := n.pullSpace(r.Context(), p.Space, caller, true)
		a.Lock()
		s = a.Rooms[p.Space]
		if !ok || s == nil || s.Source != caller || s.Deleted || s.Members[a.Admin] == nil || a.Revoked[cmd.Terminal] {
			denied(w)
			return
		}
		old, _ := json.Marshal(a.registry)
		if s.Defaults == nil {
			s.Defaults = map[string]string{}
		}
		switch p.Action {
		case "associate":
			if p.Mode == "" {
				denied(w)
				return
			}
			s.Defaults[p.Resource] = p.Mode
			s.Detached = false
		case "detach":
			s.detach(p.Resource)
		case "authorize":
			if s.Defaults[p.Resource] == "" || s.Members[p.Member] == nil {
				denied(w)
				return
			}
			m := s.Members[p.Member]
			if p.Mode == "" {
				delete(m.Grants, p.Resource)
			} else {
				m.Grants[p.Resource] = p.Mode
			}
		default:
			denied(w)
			return
		}
		a.stopAccess(p.Space, "", "")
		if !a.save(old) {
			bad(w, "未能保存授权")
			return
		}
	}
	for k, t := range a.challenges {
		if now >= t {
			delete(a.challenges, k)
		}
	}
	if len(a.challenges) > 512 {
		denied(w)
		return
	}
	out := remoteCatalog{Resources: []map[string]any{}, Nonce: token(), Grants: map[string]map[string]string{}}
	a.challenges["edit:"+out.Nonce] = now + 90
	for _, d := range n.resources() {
		out.Resources = append(out.Resources, map[string]any{"ID": d.resource, "Name": d.alias, "ReadOnly": d.ro})
	}
	if s != nil && s.Source == caller && !s.Deleted {
		out.Defaults = s.Defaults
		for k, m := range s.Members {
			out.Grants[k] = m.Grants
		}
	}
	reply(w, out)
}
func (n *node) editVia(w http.ResponseWriter, r *http.Request, v visit, in accountInput) {
	a := n.acl
	var p editPayload
	if json.Unmarshal([]byte(in.Code), &p) != nil || p.Node != n.me.ID || strings.TrimSpace(p.Target) == "" {
		denied(w)
		return
	}
	s := a.Rooms[p.Space]
	peer, found := n.get(p.Target)
	if !found || s == nil || s.Source != "" || s.Deleted || p.Space == "personal" || a.Admin != v.Account || a.Owners[p.Target] != v.Account || !verifyKey(v.Terminal, "tofo-edit-v2:"+in.Code, in.Proof) {
		denied(w)
		return
	}
	if p.Action == "associate" && !s.Links[p.Target] {
		old, _ := json.Marshal(a.registry)
		if s.Links == nil {
			s.Links = map[string]bool{}
		}
		s.Links[p.Target] = true
		s.Version++
		if !a.save(old) {
			bad(w, "无法关联节点")
			return
		}
	}
	cmd := editRequest{v.Account, v.Terminal, in.Cert, in.Proof, in.Code}
	var out remoteCatalog
	a.Unlock()
	ok := n.contact(r.Context(), peer, "remote-edit", cmd, &out)
	a.Lock()
	if !ok {
		bad(w, "节点未确认，请刷新后重试")
		return
	}
	if s == a.Rooms[p.Space] && p.Action != "list" {
		old, _ := json.Marshal(a.registry)
		if s.Participants == nil {
			s.Participants = map[string]bool{}
		}
		if s.Participants[p.Target] != (len(out.Defaults) > 0) {
			s.Participants[p.Target] = len(out.Defaults) > 0
			s.Version++
		}
		if !a.save(old) {
			bad(w, "待同步")
			return
		}
	}
	reply(w, out)
}
