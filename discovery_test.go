package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReconnectRequiresOriginalCertificate(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/info" || r.Header.Get("X-Tofo-Peer") != "1" {
			http.Error(w, "unexpected", 403)
			return
		}
		w.WriteHeader(200)
	}))
	defer s.Close()
	id := fingerprint(s.Certificate().Raw)
	wrong := fingerprint([]byte("other identity"))
	n := &node{home: t.TempDir(), cfg: identity{Peers: map[string]peer{}}}
	for _, key := range []string{id, wrong} {
		n.cfg.Peers[key] = peer{ID: key, Addr: "https://127.0.0.1:1", Access: "read"}
	}
	if n.reconnect(wrong, s.URL) || n.reconnect("unpaired", s.URL) {
		t.Fatal("unverified address accepted")
	}
	if !n.reconnect(id, s.URL) {
		t.Fatal("verified address rejected")
	}
	if n.reconnect(id, "https://127.0.0.1:2") {
		t.Fatal("reachable address changed")
	}
	var after identity
	readJSON(n.home+"/group.json", &after)
	if p := after.Peers[id]; p.Addr != s.URL || p.Access != "read" {
		t.Fatalf("bad persisted peer %+v", p)
	}
}
