package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Membership and device ownership are independent. Never trust a browser's
// asserted role, resource path, or the permissions of a forwarding peer.
type membership struct {
	Name   string
	Grants map[string]string
}
type room struct {
	Participants map[string]bool
	Blocked      map[string]bool
	PeerOwners   map[string]string
	Defaults     map[string]string
	Recipient    string
	Detached     bool
	Deleted      bool
	Ack          map[string]int64

	Source              string
	Version, ValidUntil int64
	Epoch               map[string]string
	Links               map[string]bool
	Name                string
	Paused              bool
	Members             map[string]*membership
	Requests            map[string]string
	Invite              string
	Until               int64
}
type registry struct {
	BlockGuest, BlockQuick, Remember bool
	Pending                          map[string]string
	Owners                           map[string]string
	IDs                              map[string]string
	Migration                        bool
	Binding                          *binding
	Trusted                          map[string]grant

	Admin     string
	Rooms     map[string]*room
	Terminals map[string]string
	Revoked   map[string]bool
}
type visit struct {
	Account, Terminal, Space, Name string
	Until                          int64
}
type flight struct {
	who    visit
	cancel context.CancelFunc
}
type guardedResponse struct {
	http.ResponseWriter
	ctx context.Context
}

func (g guardedResponse) Write(p []byte) (int, error) {
	if err := g.ctx.Err(); err != nil {
		return 0, err
	}
	return g.ResponseWriter.Write(p)
}
func (a *accessDB) stopAccess(space, account, terminal string) {
	for _, f := range a.flights {
		if (space == "" || f.who.Space == space) && (account == "" || account == f.who.Account) && (terminal == "" || terminal == f.who.Terminal) {
			f.cancel()
		}
	}
}

type accessDB struct {
	requests map[string]*door
	codes    map[string]*enrollment
	nearby   map[string]peer

	flights map[string]flight
	sync.Mutex
	db *sql.DB
	registry
	active     map[string]visit
	seen       map[string]int64
	challenges map[string]int64
	routes     map[string]map[string]string
}

func openAccess(home string) *accessDB {
	db, e := sql.Open(sqliteDriver, filepath.Join(home, "access.sqlite"))
	must(e)
	db.SetMaxOpenConns(1)
	_, e = db.Exec("CREATE TABLE IF NOT EXISTS policy(id INTEGER PRIMARY KEY, body BLOB NOT NULL)")
	must(e)
	a := &accessDB{seen: map[string]int64{}, flights: map[string]flight{}, routes: map[string]map[string]string{}, db: db, registry: registry{Rooms: map[string]*room{}, Terminals: map[string]string{}, Revoked: map[string]bool{}}, active: map[string]visit{}, challenges: map[string]int64{}}
	var b []byte
	e = db.QueryRow("SELECT body FROM policy WHERE id=1").Scan(&b)
	if e == nil {
		must(json.Unmarshal(b, &a.registry))
	} else if e != sql.ErrNoRows {
		must(e)
	}
	return a
}
func (a *accessDB) bound() bool { a.Lock(); defer a.Unlock(); return a.Admin != "" }
func (a *accessDB) save(old []byte) bool {
	b, _ := json.Marshal(a.registry)
	_, e := a.db.Exec("INSERT OR REPLACE INTO policy VALUES(1,?)", b)
	if e != nil {
		a.registry = registry{}
		must(json.Unmarshal(old, &a.registry))
	}
	return e == nil
}
func verifyKey(pub, msg, sig string) bool {
	dec := base64.RawURLEncoding
	raw, e := dec.DecodeString(pub)
	if e != nil || dec.EncodeToString(raw) != pub {
		return false
	}
	x, y := elliptic.Unmarshal(elliptic.P256(), raw)
	if x == nil {
		return false
	}
	s, e := dec.DecodeString(sig)
	if e != nil || len(s) != 64 {
		return false
	}
	h := sha256.Sum256([]byte(msg))
	return ecdsa.Verify(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, h[:], new(big.Int).SetBytes(s[:32]), new(big.Int).SetBytes(s[32:]))
}

type accountInput struct{ Account, Terminal, Name, Cert, Proof, Nonce, Space, Member, Resource, Mode, Code, Bind, Signature string }

func newRoom(name string, v visit) *room {
	return &room{Version: 1, Epoch: map[string]string{v.Account: token()}, Links: map[string]bool{}, Name: name, Members: map[string]*membership{v.Account: {v.Name, map[string]string{}}}, Requests: map[string]string{}}
}
func (n *node) resources() []*disk {
	if n.store.root != nil {
		return []*disk{n.store}
	}
	return n.store.mounts
}
func resourceID(d *disk) string { return d.resource }
func (n *node) account(w http.ResponseWriter, r *http.Request, op, local string) {
	a := n.acl
	now := time.Now().Unix()

	var in accountInput
	if r.Method == "POST" {
		if !decode(w, r, &in) {
			return
		}
	} else if op != "profile" {
		denied(w)
		return
	}
	a.Lock()
	defer a.Unlock()
	key := ""
	if c, e := r.Cookie(cookie(local)); e == nil {
		key = c.Value
	}
	for id, t := range a.active {
		if t.Until <= now {
			delete(a.active, id)
			delete(a.routes, id)
		}
	}
	v, ok := a.active[key]
	if strings.HasPrefix(v.Account, "guest-") {
		ok = false
	}
	ok = ok && now < v.Until && !a.Revoked[v.Terminal]
	if op == "preview" {
		if addr, tail, ok := strings.Cut(in.Code, "/#join="); ok {
			id, code, _ := strings.Cut(tail, ".")
			if id != n.me.ID {
				if !okSession(a, key) || !validURL(addr) || len(id) != 64 || len(code) != 40 {
					denied(w)
					return
				}
				a.Unlock()
				var preview map[string]any
				success := n.contact(r.Context(), peer{ID: id, Addr: addr}, "account-preview", map[string]string{"Code": code}, &preview)
				a.Lock()
				if success {
					reply(w, preview)
				} else {
					bad(w, "邀请失效或签发节点不可达")
				}
				return
			}
			in.Code = code
		}

		for _, s := range a.Rooms {
			if match(s.Invite, in.Code) && s.Until > now && !s.Deleted {
				reply(w, n.invitation(s))
				return
			}
		}
		bad(w, "邀请已失效")
		return
	}
	if op == "challenge" {
		for id, t := range a.challenges {
			if t <= now {
				delete(a.challenges, id)
			}
		}
		if len(a.challenges) > 512 {
			denied(w)
			return
		}
		id := token()
		a.challenges[id] = now + 90
		reply(w, map[string]string{"Nonce": id, "Node": n.me.ID})
		return
	}
	old, _ := json.Marshal(a.registry)
	if op == "authenticate" {
		t := a.challenges[in.Nonce]
		delete(a.challenges, in.Nonce)
		if t <= now || len(in.Name) > 96 || strings.TrimSpace(in.Name) == "" || a.Revoked[in.Terminal] || !verifyKey(in.Account, "tofo-terminal-v1:"+in.Terminal, in.Cert) || !verifyKey(in.Terminal, "tofo-login-v1:"+n.me.ID+":"+in.Nonce, in.Proof) {
			denied(w)
			return
		}
		v = visit{in.Account, in.Terminal, "", in.Name, now + 43200}
		ctrl := match(in.Bind, n.bootstrap) && now < n.bootstrapUntil
		if in.Bind != "" && in.Bind != "no" && !ctrl {
			bad(w, "本机关联已过期，请从客户端重新打开")
			return
		}
		if ctrl {
			n.bootstrap = ""
			if !verifyKey(in.Terminal, "tofo-node-v2:"+n.me.ID, in.Signature) {
				denied(w)
				return
			}
		}
		if a.Admin == "" && ctrl && in.Bind != "no" && in.Code == "" {

			a.Admin = v.Account
			a.Rooms["personal"] = newRoom("我的空间", v)
		}
		if ctrl && a.Admin == v.Account && in.Bind != "no" && verifyKey(in.Terminal, "tofo-node-v2:"+n.me.ID, in.Signature) {
			a.Binding = &binding{v.Account, in.Terminal, in.Cert, in.Signature}
		}
		if a.Admin == v.Account {
			v.Space = "personal"
		} else {
			for id, s := range a.Rooms {
				if s.Members[v.Account] != nil {
					v.Space = id
					break
				}
			}
		}

		if in.Code != "" {
			found := false
			for id, s := range a.Rooms {
				if !s.Deleted && (s.Recipient == "" || s.Recipient == v.Account) && match(s.Invite, in.Code) && s.Until > now && s.Members[v.Account] == nil {
					if s.Recipient != "" {
						s.add(v.Account, v.Name)
						v.Space = id
						s.Version++
					} else {
						s.Requests[v.Account] = v.Name
					}
					s.Invite = ""
					found = true
					break
				}
			}
			if !found {
				a.registry = registry{}
				must(json.Unmarshal(old, &a.registry))
				bad(w, "邀请无效或已过期")
				return
			}
		}
		if prev, found := a.active[key]; found {
			a.stopAccess("", prev.Account, prev.Terminal)
			delete(a.active, key)
			delete(a.routes, key)
		}
		a.Terminals[v.Terminal] = v.Account
		if !a.save(old) {
			bad(w, "无法保存身份")
			return
		}
		key = token()
		a.active[key] = v
		a.seen[key] = time.Now().Unix()
		a.routes[key] = map[string]string{}
		http.SetCookie(w, &http.Cookie{Name: cookie(local), Value: key, Path: "/", HttpOnly: true, Secure: local == "", SameSite: http.SameSiteStrictMode})
		targets := []string{}
		if v.Account != "" {
			for id := range n.paired() {
				targets = append(targets, id)
			}
		}
		reply(w, map[string]any{"Targets": targets, "Until": v.Until})
		return
	}
	if !ok {
		http.Error(w, "请重新登录", 401)
		return
	}
	admin := v.Account == a.Admin
	s := a.Rooms[in.Space]
	switch op {
	case "remote":
		n.editVia(w, r, v, in)
		return
	case "join":
		if admin && strings.Contains(in.Code, "/#join=") && !strings.Contains(in.Code, "/#join="+n.me.ID+".") {
			a.Unlock()
			ok := n.remoteJoin(r.Context(), in.Code, v.Name)
			a.Lock()
			if !ok {
				bad(w, "邀请失效或签发节点暂不可达")
				return
			}
			reply(w, true)
			return
		}
		if _, tail, ok := strings.Cut(in.Code, "/#join="+n.me.ID+"."); ok {
			in.Code = tail
		}

		for id, x := range a.Rooms {
			if match(x.Invite, in.Code) && x.Until > now && !x.Deleted && x.Members[v.Account] == nil && (x.Recipient == "" || x.Recipient == v.Account) {
				if x.Recipient != "" {
					x.add(v.Account, v.Name)
					v.Space = id
					a.active[key] = v
					a.seen[key] = time.Now().Unix()
					x.Version++
				} else {
					x.Requests[v.Account] = v.Name
				}
				x.Invite = ""
				if !a.save(old) {
					bad(w, "无法保存申请")
					return
				}
				reply(w, true)
				return
			}
		}
		bad(w, "邀请已失效或指定了其他账号")
		return
	case "import":
		if !admin || len(in.Code) != 104 {
			denied(w)
			return
		}
		a.Unlock()
		success := n.pullSpace(r.Context(), in.Code[64:], in.Code[:64], true)
		a.Lock()
		if !success {
			bad(w, "请核对节点配对、空间编号和成员资格")
			return
		}
		reply(w, true)
		return
	case "delegate":
		if a.routes[key] == nil {
			denied(w)
			return
		}
		if _, ok := n.get(in.Member); !ok {
			denied(w)
			return
		}
		space := in.Space
		if space == "" {
			space = "personal"
		}
		room := a.Rooms[space]
		if room == nil || room.Members[v.Account] == nil || !a.canRoute(room, space, in.Member, v.Account) {
			denied(w)
			return
		}
		d := delegation{v.Account, v.Terminal, in.Cert, in.Proof, n.me.ID, in.Member, v.Until, space, room.Epoch[v.Account]}
		if !d.valid() {
			denied(w)
			return
		}
		raw, _ := json.Marshal(d)
		a.routes[key][space+in.Member] = base64.RawURLEncoding.EncodeToString(raw)
		reply(w, true)
		return
	case "profile":
		spaces := map[string]*room{}
		for id, x := range a.Rooms {
			if x.Deleted {
				continue
			}
			if admin && x.Members[v.Account] != nil {
				spaces[id] = x
			} else if m := x.Members[v.Account]; m != nil {
				spaces[id] = &room{Name: x.Name, Paused: x.Paused, Members: map[string]*membership{v.Account: m}, Epoch: map[string]string{v.Account: x.Epoch[v.Account]}, Source: x.Source, ValidUntil: x.ValidUntil}
			}
		}
		terms := []string{}
		for k, id := range a.Terminals {
			if id == v.Account && !a.Revoked[k] {
				terms = append(terms, k)
			}
		}
		resources := []map[string]any{}
		if admin {
			for _, d := range n.resources() {
				resources = append(resources, map[string]any{"Name": d.alias, "ID": resourceID(d), "ReadOnly": d.ro})
			}
		}
		targets := map[string][]string{}
		for sid, x := range spaces {
			for id := range n.paired() {
				if a.canRoute(x, sid, id, v.Account) {
					targets[sid] = append(targets[sid], id)
				}
			}
		}
		n.mu.Lock()
		address := n.urls[0]
		n.mu.Unlock()
		owners := map[string]string{}
		pending := 0
		if admin {
			owners = a.Owners
			pending = len(a.Pending)
		}
		reply(w, map[string]any{"Address": address, "Pending": pending, "Owners": owners, "Targets": targets, "Me": v, "Admin": admin, "Rooms": spaces, "Resources": resources, "Terminals": terms, "Peers": n.adminPeers(admin), "Node": n.me.ID})
		return
	case "sync":
		if !admin || s == nil || s.Source == "" {
			denied(w)
			return
		}
		source := s.Source
		a.Unlock()
		success := n.pullSpace(r.Context(), in.Space, source, false)
		a.Lock()
		if !success {
			bad(w, "来源节点暂不可达")
			return
		}
		reply(w, true)
		return
	case "quit":
		if s == nil || admin || s.Source != "" || s.Members[v.Account] == nil {
			denied(w)
			return
		}
		s.Version++
		a.stopAccess(in.Space, v.Account, "")
		delete(s.Members, v.Account)
		delete(s.Epoch, v.Account)
		v.Space = ""
		a.active[key] = v
		a.seen[key] = time.Now().Unix()
	case "switch":
		if s == nil || s.Deleted || s.Members[v.Account] == nil {
			denied(w)
			return
		}
		a.stopAccess(v.Space, v.Account, v.Terminal)
		v.Space = in.Space
		a.active[key] = v
		a.seen[key] = time.Now().Unix()
		reply(w, true)
		return
	case "revoke":
		if in.Terminal == v.Terminal || a.Terminals[in.Terminal] != v.Account {
			denied(w)
			return
		}
		a.stopAccess("", "", in.Terminal)
		a.Revoked[in.Terminal] = true
		for _, r := range a.Rooms {
			if r.Source == "" {
				r.Version++
			}
		}
	case "create":
		if !admin || len(in.Name) > 96 || strings.TrimSpace(in.Name) == "" {
			denied(w)
			return
		}
		id := token()
		a.Rooms[id] = newRoom(in.Name, v)
		v.Space = id
		a.active[key] = v
		a.seen[key] = time.Now().Unix()
	default:
		if !admin || s == nil || s.Members[v.Account] == nil || s.Deleted || in.Space == "personal" {
			denied(w)
			return
		}
		if s.Source != "" && s.ValidUntil <= now && op != "pause" && op != "detach" && op != "leave" {
			bad(w, "授权已过期，请先同步空间")
			return
		}
		if s.Source != "" && op != "pause" && op != "authorize" && op != "leave" && op != "associate" && op != "detach" {
			denied(w)
			return
		}
		if s.Source == "" {
			s.Version++
		}
		switch op {
		case "exclude":
			if !s.Links[in.Member] {
				denied(w)
				return
			}
			if s.Blocked == nil {
				s.Blocked = map[string]bool{}
			}
			s.Blocked[in.Member] = true
		case "dissolve":
			a.stopAccess(in.Space, "", "")
			s.Deleted = true
			s.Members = map[string]*membership{}
			s.Epoch = nil
			s.Defaults = nil
			s.Invite = ""
		case "associate", "detach":
			if !n.validResource(in.Resource, in.Mode) {
				denied(w)
				return
			}
			if s.Defaults == nil {
				s.Defaults = map[string]string{}
			}
			if op == "detach" {
				a.stopAccess(in.Space, "", "")
				s.detach(in.Resource)
			} else {
				s.Defaults[in.Resource] = in.Mode
				s.Detached = false
				a.stopAccess(in.Space, "", "")
			}
		case "leave":
			if s.Source == "" {
				denied(w)
				return
			}
			a.stopAccess(in.Space, "", "")
			delete(a.Rooms, in.Space)
		case "link":
			if _, ok := n.get(in.Member); !ok {
				denied(w)
				return
			}
			if s.Links == nil {
				s.Links = map[string]bool{}
			}
			s.Links[in.Member] = true
		case "pause":
			s.Paused = !s.Paused
			if s.Paused {
				a.stopAccess(in.Space, "", "")
			}
		case "invite-member":
			if in.Member != "" && (len(in.Member) != 87 || s.Members[in.Member] != nil) {
				bad(w, "请指定尚未加入的有效账号")
				return
			}
			s.Recipient = in.Member
			s.Invite = token()
			s.Until = now + 86400
		case "approve-member", "reject-member":
			name, found := s.Requests[in.Member]
			if !found {
				denied(w)
				return
			}
			delete(s.Requests, in.Member)
			if op == "approve-member" {
				if s.Epoch == nil {
					s.Epoch = map[string]string{}
				}
				s.Epoch[in.Member] = token()
				s.Members[in.Member] = &membership{name, map[string]string{}}
			}
		case "remove-member":
			if in.Member == a.Admin {
				denied(w)
				return
			}
			a.stopAccess(in.Space, in.Member, "")
			delete(s.Members, in.Member)
			delete(s.Epoch, in.Member)
			for k, t := range a.active {
				if t.Account == in.Member && t.Space == in.Space {
					delete(a.active, k)
				}
			}
		case "authorize":
			m := s.Members[in.Member]
			if m == nil || s.Members[a.Admin] == nil {
				denied(w)
				return
			}
			valid := false
			for _, d := range n.resources() {
				if resourceID(d) == in.Resource && (in.Mode == "" || in.Mode == "read" || in.Mode == "deny" || (in.Mode == "write" || in.Mode == "upload") && !d.ro) {
					valid = true
				}
			}
			if !valid {
				denied(w)
				return
			}
			a.stopAccess(in.Space, in.Member, "")
			if s.Defaults == nil {
				s.Defaults = map[string]string{}
			}
			if _, exists := s.Defaults[in.Resource]; !exists {
				s.Defaults[in.Resource] = "deny"
			}
			s.Detached = false
			if in.Mode == "" {
				delete(m.Grants, in.Resource)
			} else {
				m.Grants[in.Resource] = in.Mode
			}
		default:
			denied(w)
			return
		}
	}
	if !a.save(old) {
		bad(w, "配置保存失败")
		return
	}
	reply(w, true)
}

// Resolve every path against the target node's current membership. A projected
// catalog references live disks without copying any index locks or trash.
func (n *node) accountFile(w http.ResponseWriter, r *http.Request, op, local string) bool {
	c, e := r.Cookie(cookie(local))
	if e != nil {
		return false
	}
	a := n.acl
	a.Lock()
	v, ok := a.active[c.Value]
	if !ok {
		a.Unlock()
		return false
	}
	if op == "logout" && r.Method == "POST" {
		if strings.HasPrefix(v.Account, "guest-") {
			http.SetCookie(w, &http.Cookie{Name: "tofoTrusted", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		a.stopAccess("", v.Account, v.Terminal)
		delete(a.active, c.Value)
		delete(a.routes, c.Value)
		a.Unlock()
		reply(w, true)
		return true
	}
	if v.Until <= time.Now().Unix() || a.Revoked[v.Terminal] {
		delete(a.active, c.Value)
		delete(a.routes, c.Value)
		a.Unlock()
		http.Error(w, "登录失效", 401)
		return true
	}
	a.seen[c.Value] = time.Now().Unix()
	n.lastRequest.Store(time.Now().UnixMilli())
	s := a.Rooms[v.Space]
	own := v.Account == a.Admin
	view := &disk{mu: n.store.mu}
	writable := map[string]bool{}
	upload := map[string]bool{}
	guest, temporary := a.Trusted[v.Account]
	if strings.HasPrefix(v.Account, "guest-") && (!temporary || guest.Until <= time.Now().Unix() || a.BlockGuest) {
		a.Unlock()
		denied(w)
		return true
	}
	if op == "nearby" {
		a.Unlock()
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !lan(net.ParseIP(host)) || r.Method != "GET" {
			denied(w)
			return true
		}
		reply(w, n.visibleBeacons(time.Now()))
		return true
	}
	quick := temporary && !a.BlockQuick
	if temporary && guest.Until > time.Now().Unix() {
		for _, d := range n.resources() {
			if mode := guest.Modes[d.resource]; mode != "" {
				view.mounts = append(view.mounts, d)
				writable[d.alias] = mode == "write" && !d.ro
			}
		}
	}

	if s != nil && !s.Deleted && !s.Paused && (s.Source == "" || s.ValidUntil > time.Now().Unix()) && s.Members[v.Account] != nil && s.Members[a.Admin] != nil {
		for _, d := range n.resources() {
			mode := s.Defaults[d.resource]
			if override := s.Members[v.Account].Grants[d.resource]; override != "" {
				mode = override
			}
			if mode == "upload" && !d.ro {
				upload[d.alias] = true
			}
			if mode == "upload" || mode == "read" || mode == "write" || own && v.Space == "personal" {
				view.mounts = append(view.mounts, d)
				writable[d.alias] = (own && v.Space == "personal" || mode == "write") && !d.ro
			}
		}
	}
	q := r.URL.Query()
	targets := map[string]peer{}
	proof := ""
	if s != nil && !s.Paused && !s.Deleted && s.Members[v.Account] != nil && (s.Source == "" || s.ValidUntil > time.Now().Unix()) && len(a.routes[c.Value]) != 0 {
		for id, p := range n.paired() {
			if a.canRoute(s, v.Space, id, v.Account) && a.routes[c.Value][v.Space+id] != "" {
				targets[id] = p
			}
		}
		proof = a.routes[c.Value][v.Space+q.Get("node")]
	}
	if op != "state" && op != "info" {
		id := token()
		until := v.Until
		if s != nil && s.Source != "" && s.ValidUntil < until {
			until = s.ValidUntil
		}
		ctx, cancel := context.WithDeadline(r.Context(), time.Unix(until, 0))
		a.flights[id] = flight{v, cancel}
		defer func() { cancel(); a.Lock(); delete(a.flights, id); a.Unlock() }()
		r = r.WithContext(ctx)
		w = guardedResponse{w, ctx}
	}
	a.Unlock()
	if op == "state" {
		reply(w, map[string]any{"Personal": own && v.Space == "personal", "Account": !temporary, "Quick": quick, "Visitor": temporary, "Peers": targets, "Instance": n.instance + v.Space + v.Account, "Me": n.me})
		return true
	}
	if id := q.Get("node"); id != "" && id != n.me.ID {
		if t, ok := targets[id]; ok && proof != "" {
			switch op {
			case "info", "list", "scan", "file", "thumb", "poster", "upload", "mkdir", "move", "delete":
				n.forwardWith(w, r, t, proof)
				return true
			}
		}
		denied(w)
		return true
	}
	if op == "info" {
		roots, _ := view.describe("read")
		write := false
		for i, x := range roots {
			roots[i].Upload = upload[x.Alias]
			roots[i].Writable = writable[x.Alias]
			write = write || roots[i].Writable
		}
		reply(w, map[string]any{"Mounts": roots, "Shared": len(roots) > 0, "Writable": write, "Me": n.me, "Capacity": [2]int{}, "Access": "read", "Alias": "资源"})
		return true
	}
	if quick && ((op == "quick" && r.Method == "GET") || (op == "drop" && r.Method == "POST") || ((op == "file" || op == "thumb") && r.Method == "GET" && strings.HasPrefix(q.Get("path"), "@/"))) {
		n.store.routeDisk(w, r, op, op == "drop")
		return true
	}
	if own && v.Space == "personal" {
		switch op {
		case "quick", "trash", "drop", "withdraw", "publish", "restore":
			n.store.routeDisk(w, r, op, true)
			return true
		case "file", "thumb":
			if strings.HasPrefix(q.Get("path"), "@/") {
				n.store.routeDisk(w, r, op, true)
				return true
			}
		}
	}
	if op == "quick" || op == "trash" {
		reply(w, []item{})
		return true
	}
	p := q.Get("path")
	if len(view.mounts) == 0 || strings.HasPrefix(p, "@/") {
		denied(w)
		return true
	}
	prefix, _, _ := strings.Cut(p, "/")
	if op == "upload" && upload[prefix] {
		writable[prefix] = true
	}
	switch op {
	case "list", "scan", "file", "thumb", "poster", "compat":
		if r.Method != "GET" {
			denied(w)
			return true
		}
		if op == "poster" || op == "compat" {
			if d, _ := view.resolve(p); d == nil || len(n.store.mounts) == 0 {
				denied(w)
				return true
			}
			if op == "poster" {
				n.poster(w, r)
			} else {
				n.compatible(w, r, nil)
			}
			return true
		}
	case "upload", "mkdir", "move", "delete":
		if r.Method != "POST" || !writable[prefix] {
			denied(w)
			return true
		}
	default:
		denied(w)
		return true
	}
	view.routeDisk(w, r, op, writable[prefix])
	return true
}

func (n *node) adminPeers(admin bool) map[string]peer {
	if admin {
		return n.paired()
	}
	return nil
}
