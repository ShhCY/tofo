package main

import (
	"net/http"
	"time"
)

// A ticket only permits depositing one file. Consuming before reading the
// stream prevents concurrent redemption. It never grants listing or download.
func (n *node) inbox(w http.ResponseWriter, r *http.Request, op, local string) {
	if r.Method != "POST" {
		denied(w)
		return
	}
	if op == "receive" && n.localControl(r, local) {
		n.mu.Lock()
		n.deposit = token()
		n.depositUntil = time.Now().Add(5 * time.Minute)
		link := n.urls[0] + "/#send=" + n.deposit
		n.mu.Unlock()
		reply(w, link)
		return
	}
	n.mu.Lock()
	ok := op == "deposit" && match(n.deposit, r.Header.Get("X-Tofo-Deposit")) && time.Now().Before(n.depositUntil)
	if ok {
		n.deposit = ""
	}
	n.mu.Unlock()
	if !ok {
		denied(w)
		return
	}
	if r.ContentLength < 0 || r.ContentLength > 1<<30 {
		bad(w, "单次快传上限为 1 GiB")
		return
	}
	if e := n.store.ingest(r.Context(), r.URL.Query().Get("path"), true, r.Body, r.ContentLength, nil, nil); e != nil {
		bad(w, e.Error())
		return
	}
	reply(w, true)
}
