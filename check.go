package main

import (
	"net/http"
	"strings"
	"time"
)

type checkRun struct {
	Mode, Proof     string
	Deadline, Start int64
	Samples         []int
	Finished        bool
}

func (n *node) check(w http.ResponseWriter, r *http.Request, op, local string) {
	a := n.acl
	if r.Method != "POST" {
		denied(w)
		return
	}
	var data struct {
		ID, Mode, Proof string
		Samples         []int
		Finished        bool
	}
	if !decode(w, r, &data) {
		return
	}
	admin := n.localControl(r, local)
	a.Lock()
	defer a.Unlock()
	now := time.Now().Unix()
	for id, x := range a.checks {
		if x.Deadline < now {
			delete(a.checks, id)
		}
	}
	x := a.checks[data.ID]
	if op == "check-new" && admin && (data.Mode == "2" || data.Mode == "10" || data.Mode == "30") {
		if len(a.checks) > 100 {
			bad(w, "暂无可用地址或任务过多")
			return
		}
		n.mu.Lock()
		address := n.urls[0]
		n.mu.Unlock()
		id := token()
		a.checks[id] = &checkRun{Mode: data.Mode, Deadline: now + 300}
		reply(w, map[string]string{"ID": id, "URL": strings.TrimSuffix(address, "/") + "/#check=" + id})
		return
	}
	if x == nil {
		bad(w, "检测已结束或链接失效")
		return
	}
	switch {
	case op == "check-cancel" && admin:
		delete(a.checks, data.ID)
		reply(w, true)
	case op == "check-status" && admin:
		reply(w, x)
	case op == "check-join" && x.Start == 0:
		x.Proof = token()
		x.Start = now
		x.Deadline = now + 3600
		reply(w, x)
	case op == "check-ping" && match(x.Proof, data.Proof) && !x.Finished && len(data.Samples) <= 45:
		x.Samples = data.Samples
		x.Finished = data.Finished
		reply(w, true)
	default:
		denied(w)
	}
}
