package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"
)

type grant struct {
	Name  string
	Modes map[string]string
	Until int64
}
type door struct {
	ID, Code, Name  string
	Until           int64
	secret, account string
	remember        bool
}

func digits() string {
	x, e := rand.Int(rand.Reader, big.NewInt(1000000))
	must(e)
	return fmt.Sprintf("%06d", x.Int64())
}
func (n *node) doorAPI(w http.ResponseWriter, r *http.Request, op string, ctrl bool) {
	var in struct{ ID, Secret, Mode, Resources, Remember string }
	if r.Method != "POST" || !decode(w, r, &in) {
		return
	}
	a := n.acl
	const local = ""
	a.Lock()
	defer a.Unlock()
	now := time.Now().Unix()
	for id, x := range a.requests {
		if x.Until <= now {
			delete(a.requests, id)
		}
	}
	for id, x := range a.Trusted {
		if x.Until <= now {
			delete(a.Trusted, id)
		}
	}
	x := a.requests[in.ID]
	switch op {
	case "door-request":
		if a.BlockGuest {
			bad(w, "本节点已关闭免账号访问")
			return
		}
		if len(a.requests) >= 32 {
			bad(w, "请求过多，请稍后再试")
			return
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		x = &door{ID: token(), Code: digits(), Name: host + " · " + r.UserAgent(), Until: now + 180, secret: token()}
		a.requests[x.ID] = x
		fmt.Println("ACCESS pending")
		reply(w, map[string]string{"ID": x.ID, "Code": x.Code, "Secret": x.secret})
		return
	case "door-cancel":
		if x == nil || !match(x.secret, in.Secret) {
			denied(w)
			return
		}
		delete(a.requests, in.ID)
		reply(w, true)
		return
	case "door-poll":
		var who string
		if a.BlockGuest {
			denied(w)
			return
		}
		if in.ID == "resume" && !a.Remember {
			reply(w, false)
			return
		}
		if in.ID == "resume" {
			if c, e := r.Cookie("tofoTrusted"); e == nil {
				who = "guest-" + fingerprint([]byte(c.Value))
			}
		} else {
			if x == nil || !match(x.secret, in.Secret) {
				bad(w, "请求被拒绝或已过期")
				return
			}
			if x.account == "" {
				reply(w, false)
				return
			}
			who = x.account
			if x.remember {
				http.SetCookie(w, &http.Cookie{Name: "tofoTrusted", Value: x.secret, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 2592000})
			}
			delete(a.requests, in.ID)
		}
		g, ok := a.Trusted[who]
		if !ok || g.Until <= now {
			reply(w, false)
			return
		}
		key := token()
		a.active[key] = visit{who, key, "", g.Name, min(g.Until, now+43200)}
		a.seen[key] = now
		http.SetCookie(w, &http.Cookie{Name: cookie(local), Value: key, Path: "/", Secure: local == "", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		reply(w, true)
		return
	}
	if !ctrl {
		denied(w)
		return
	}
	old, _ := json.Marshal(a.registry)
	switch op {
	case "door-list":
		resources := map[string]string{}
		for _, d := range n.resources() {
			resources[d.resource] = d.alias
		}
		online := map[string]string{}
		for key := range a.seen {
			if _, ok := a.active[key]; !ok {
				delete(a.seen, key)
			}
		}
		for key, v := range a.active {
			if v.Until <= now || a.Revoked[v.Terminal] {
				delete(a.active, key)
				delete(a.routes, key)
				continue
			}
			if now-a.seen[key] <= 60 {
				online[fingerprint([]byte(key))] = v.Name
			}
		}
		pending := []*door{}
		for _, p := range a.requests {
			if p.account == "" {
				pending = append(pending, p)
			}
		}
		spaces := map[string]any{}
		for id, s := range a.Rooms {
			if id != "personal" && !s.Deleted && !s.Detached {
				spaces[id] = map[string]any{"Name": s.Name, "Paused": s.Paused, "Source": s.Source}
			}
		}
		reply(w, map[string]any{"Fingerprint": n.me.ID, "Rx": n.rx.Load(), "Tx": n.tx.Load(), "Online": online, "Guest": !a.BlockGuest, "Quick": !a.BlockQuick, "Remember": a.Remember, "Spaces": spaces, "Pending": pending, "Active": a.Trusted, "Resources": resources, "Migration": a.Migration, "Bound": a.Admin != ""})
		return
	case "door-end":
		for key, v := range a.active {
			if fingerprint([]byte(key)) == in.ID {
				a.stopAccess("", v.Account, v.Terminal)
				delete(a.active, key)
				delete(a.routes, key)
			}
		}
	case "door-policy":
		switch in.ID {
		case "guest":
			a.BlockGuest = in.Mode != "on"
		case "quick":
			a.BlockQuick = in.Mode != "on"
		case "remember":
			a.Remember = in.Mode == "on"
		default:
			denied(w)
			return
		}
		if a.BlockGuest || (in.ID == "remember" && !a.Remember) {
			clear(a.Trusted)
			clear(a.requests)
		}
		for key, v := range a.active {
			if strings.HasPrefix(v.Account, "guest-") {
				a.stopAccess("", v.Account, v.Terminal)
				if _, ok := a.Trusted[v.Account]; !ok {
					delete(a.active, key)
				}
			}
		}
	case "door-approve":
		if a.BlockGuest || x == nil || x.account != "" {
			bad(w, "请求已失效")
			return
		}
		modes := map[string]string{}
		for _, id := range strings.Split(in.Resources, ",") {
			if id == "" && !a.BlockQuick && in.Resources == "" {
				break
			}
			if !n.validResource(id, "read") {
				bad(w, "请选择资源")
				return
			}
			modes[id] = "read"
			if in.Mode == "write" && n.validResource(id, "write") {
				modes[id] = "write"
			}
		}
		until := now + 43200
		if a.Remember && in.Remember == "yes" {
			until = now + 2592000
			x.remember = true
		}
		x.account = "guest-" + fingerprint([]byte(x.secret))
		a.Trusted[x.account] = grant{x.Name, modes, until}
	case "door-reject":
		delete(a.requests, in.ID)
	case "door-disconnect":
		if _, ok := a.Trusted[in.ID]; !ok {
			denied(w)
			return
		}
		a.stopAccess("", in.ID, "")
		delete(a.Trusted, in.ID)
		for k, v := range a.active {
			if v.Account == in.ID {
				delete(a.active, k)
			}
		}
	case "door-migrate":
		if !a.Migration {
			denied(w)
			return
		}
		n.mu.Lock()
		err := n.save()
		n.mu.Unlock()
		if err != nil {
			bad(w, "无法保存")
			return
		}
		a.Migration = false
	case "door-space":
		s := a.Rooms[in.ID]
		if s == nil || in.ID == "personal" {
			denied(w)
			return
		}
		a.stopAccess(in.ID, "", "")
		if in.Mode == "leave" {
			for id := range s.Defaults {
				s.detach(id)
			}
			s.Detached = true
		} else {
			s.Paused = !s.Paused
		}
	default:
		denied(w)
		return
	}
	if n.pendingAccessLocked() == 0 {
		fmt.Println("ACCESS cleared")
	}
	if !a.save(old) {
		bad(w, "保存失败")
		return
	}
	reply(w, true)
}
func (n *node) pendingAccessLocked() int {
	count := 0
	for _, v := range n.acl.requests {
		if v.account == "" && v.Until > time.Now().Unix() {
			count++
		}
	}
	return count
}
func okSession(a *accessDB, key string) bool {
	v := a.active[key]
	return v.Account == a.Admin && v.Until > time.Now().Unix() && !a.Revoked[v.Terminal]
}
