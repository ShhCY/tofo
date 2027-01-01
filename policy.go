package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func (s *room) add(id, name string) {
	if s.Epoch == nil {
		s.Epoch = map[string]string{}
	}
	s.Epoch[id] = token()
	s.Members[id] = &membership{name, map[string]string{}}
}
func (s *room) detach(id string) {
	delete(s.Defaults, id)
	for _, m := range s.Members {
		delete(m.Grants, id)
	}
	s.Detached = len(s.Defaults) == 0
}
func (n *node) validResource(id, mode string) bool {
	for _, d := range n.resources() {
		if d.resource == id {
			return mode == "" || mode == "deny" || mode == "read" || !d.ro && (mode == "write" || mode == "upload")
		}
	}
	return false
}

// A new selection at the same path receives a new identity. Paused mounts
// keep their identity, even though no disk handle is opened for them.
func (n *node) preparePolicy(raw string) {
	a := n.acl
	if a.Owners == nil {
		a.Owners = map[string]string{}
	}
	a.requests = map[string]*door{}
	a.codes = map[string]*enrollment{}
	a.nearby = map[string]peer{}
	old, _ := json.Marshal(a.registry)
	if a.IDs == nil {
		group, _ := json.Marshal(n.cfg)
		if a.Admin != "" || len(n.cfg.Peers) > 0 {
			file := filepath.Join(n.home, "before-alpha2.json")
			if _, err := os.Stat(file); os.IsNotExist(err) {
				must(persist(file, map[string]any{"Policy": json.RawMessage(old), "Group": json.RawMessage(group), "Mounts": raw}))
			}
			a.Migration = true
			for _, s := range a.Rooms {
				for _, m := range s.Members {
					m.Grants = map[string]string{}
				}
			}
		}
	}
	if !a.Migration && a.IDs != nil {
		if _, e := os.Stat(filepath.Join(n.home, "before-alpha2.json")); e == nil {
			for id, p := range n.cfg.Peers {
				if p.Access != "identity" || a.Owners[id] == "" {
					delete(n.cfg.Peers, id)
				}
			}
		}
	}
	if a.Migration {
		n.cfg.Peers = map[string]peer{}
	}
	if a.Trusted == nil {
		a.Trusted = map[string]grant{}
	}
	ids := map[string]string{}
	var specs []mountSpec
	if raw != "" {
		must(json.Unmarshal([]byte(raw), &specs))
	}
	if n.store.root != nil {
		specs = []mountSpec{{Dir: n.store.base, Alias: n.store.alias}}
	}
	for _, spec := range specs {
		key := fingerprint([]byte(filepath.Clean(spec.Dir) + "\x00" + spec.UID))
		id := a.IDs[key]
		if id == "" {
			id = token()
		}
		ids[key] = id
		for _, d := range n.resources() {
			if !spec.Disabled && d.alias == spec.Alias {
				d.resource = id
			}
		}
	}
	for k, id := range a.IDs {
		if ids[k] == "" {
			for _, s := range a.Rooms {
				s.detach(id)
			}
			for _, g := range a.Trusted {
				delete(g.Modes, id)
			}
		}
	}
	a.IDs = ids
	if s := a.Rooms["personal"]; s != nil {
		s.Name = "我的空间"
	}
	if !a.save(old) {
		panic("无法保存资源身份")
	}
}

func (a *accessDB) canRoute(s *room, space, id, user string) bool {
	if space == "personal" {
		return a.Admin == user && (a.Owners[id] == "" || a.Owners[id] == user)
	}
	if !s.Links[id] || s.Blocked[id] || s.Source == "" && !s.Participants[id] {
		return false
	}
	owner := a.Owners[id]
	if s.PeerOwners[id] != "" {
		owner = s.PeerOwners[id]
	}
	return owner == "" || s.Members[owner] != nil
}
func (n *node) invitation(s *room) map[string]any {
	modes := map[string]string{}
	for _, d := range n.resources() {
		if mode := s.Defaults[d.resource]; mode != "" && mode != "deny" {
			if d.ro {
				mode = "read"
			}
			modes[d.alias] = mode
		}
	}
	return map[string]any{"Name": s.Name, "Modes": modes, "Targeted": s.Recipient != ""}
}
