package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// LAN announcements are hints only. A matching, paired TLS identity must
// answer on the advertised port before a new address is persisted.
func discoveryTag(id string, slot int64) string {
	return fingerprint([]byte(fmt.Sprintf("Tofo/3/%d/%s", slot, id)))[:24]
}
func (n *node) discover(bind, port string) {
	if bind == "127.0.0.1" {
		return
	}
	const group = "239.255.84.30:42867"
	addr, _ := net.ResolveUDPAddr("udp4", group)
	// Sending does not require a working receiver (some mobile networks
	// disable multicast membership until the first Wi-Fi connection).
	n.jobs.Go(func() {
		for n.ctx.Err() == nil {
			if runtime.GOOS == "windows" && bind == "0.0.0.0" {
				var ips []string
				for _, ip := range addresses() {
					if !ip.IsLoopback() {
						ips = append(ips, ip.String())
					}
				}
				n.updateAddresses(strings.Join(ips, ","), bind, port)
			}
			n.mu.Lock()
			urls := append([]string{}, n.urls...)

			n.mu.Unlock()
			n.acl.Lock()
			tag := "-"
			if n.acl.Binding != nil {
				tag = discoveryTag(n.acl.Admin, time.Now().Unix()/300)
			}
			for k, x := range n.acl.codes {
				if x.Until <= time.Now().Unix() {
					delete(n.acl.codes, k)
				}
			}
			announce := n.acl.Binding != nil || len(n.acl.codes) > 0
			n.acl.Unlock()
			// Advertise a rotating hint even before pairing. Never include a device name or file path.
			{
				msg := []byte("Tofo/3 " + discoveryTag(n.me.ID, time.Now().Unix()/300) + " " + port)
				if announce {
					msg = []byte("Tofo/4 " + n.me.ID + "." + tag + " " + port)
				}
				for _, s := range urls {
					ip, _, _ := net.SplitHostPort(strings.TrimPrefix(s, "https://"))
					if !lan(net.ParseIP(ip)) || net.ParseIP(ip).IsLoopback() {
						continue
					}
					c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(ip)})
					if err == nil {
						c.WriteToUDP(msg, addr)
						c.Close()
					}
				}
			}
			select {
			case <-n.ctx.Done():
				return
			case <-time.After(12 * time.Second):
			}
		}
	})
	var buf [128]byte
	recent := map[string]time.Time{}
	pending := make(chan struct{}, 3)
	var conn *net.UDPConn
	var membership string
	var warned bool
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	for n.ctx.Err() == nil {
		n.mu.Lock()
		network := strings.Join(n.urls, ",")
		n.mu.Unlock()
		if conn == nil || network != membership {
			if conn != nil {
				conn.Close()
			}
			var e error
			conn, e = net.ListenMulticastUDP("udp4", nil, addr)
			if e != nil {
				if !warned {
					fmt.Println("自动发现暂不可用，将自动重试")
					warned = true
				}
				select {
				case <-n.ctx.Done():
					return
				case <-time.After(12 * time.Second):
				}
				continue
			}
			warned = false
			membership = network
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		size, src, err := conn.ReadFromUDP(buf[:])
		if err != nil {
			if !errors.Is(err, os.ErrDeadlineExceeded) {
				conn.Close()
				conn = nil
				time.Sleep(time.Second)
			}
			continue
		}
		if !lan(src.IP) || src.IP.IsLoopback() {
			continue
		}
		fields := strings.Fields(string(buf[:size]))
		if len(fields) != 3 || fields[0] != "Tofo/3" && fields[0] != "Tofo/4" {
			continue
		}
		p, e := strconv.Atoi(fields[2])
		if e != nil || p < 1 || p > 65535 {
			continue
		}
		candidate := "https://" + net.JoinHostPort(src.IP.String(), strconv.Itoa(p))
		if fields[0] == "Tofo/3" && len(fields[1]) == 24 || fields[0] == "Tofo/4" && len(fields[1]) >= 66 {
			n.noteBeacon(candidate, time.Now())
		}
		var peerID string
		now := time.Now()
		slot := now.Unix() / 300
		if fields[0] == "Tofo/4" {
			id, tag, _ := strings.Cut(fields[1], ".")
			if len(id) == 64 && id != n.me.ID && now.Sub(recent[id]) > 5*time.Second {
				select {
				case pending <- struct{}{}:
					recent[id] = now
					n.jobs.Go(func() { defer func() { <-pending }(); n.observe(peer{ID: id, Addr: candidate}, tag) })
				default:
				}
			}
			continue
		}
		n.mu.Lock()
		for id, known := range n.cfg.Peers {
			if known.Addr == candidate || now.Sub(recent[id]) < 10*time.Second {
				continue
			}
			for i := slot - 1; i <= slot+1; i++ {
				if discoveryTag(id, i) == fields[1] {
					peerID = id
					break
				}
			}
			if peerID != "" {
				break
			}
		}
		n.mu.Unlock()
		if peerID == "" {
			continue
		}
		select {
		case pending <- struct{}{}:
			recent[peerID] = now
			n.jobs.Go(func() { defer func() { <-pending }(); n.reconnect(peerID, candidate) })
		default:
		}
	}
}
func (n *node) confirmed(p peer) bool {
	base := n.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, 3*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", p.Addr+"/api/info", nil)
	if e != nil {
		return false
	}
	req.Header.Set("X-Tofo-Peer", "1")
	res, e := n.client(p).Do(req)
	if e != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
func (n *node) reconnect(id, candidate string) bool {
	old, ok := n.get(id)
	if !ok || !validURL(candidate) || old.Addr == candidate || n.confirmed(old) {
		return false
	}
	proposed := old
	proposed.Addr = candidate
	if !n.confirmed(proposed) {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.cfg.Peers[id] != old || (n.ctx != nil && n.ctx.Err() != nil) {
		return false
	}
	n.cfg.Peers[id] = proposed
	if n.save() != nil {
		n.cfg.Peers[id] = old
		return false
	}
	fmt.Println("已核验并更新设备地址 " + candidate)
	return true
}

// Discovery is a browser navigation hint only. No server-side fetch or implicit grant.
func (n *node) noteBeacon(addr string, now time.Time) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, self := range n.urls {
		if self == addr {
			return
		}
	}
	if n.beacons == nil {
		n.beacons = map[string]time.Time{}
	}
	for a, t := range n.beacons {
		if now.Sub(t) > 40*time.Second {
			delete(n.beacons, a)
		}
	}
	if _, ok := n.beacons[addr]; ok || len(n.beacons) < 32 {
		n.beacons[addr] = now
	}
}
func (n *node) visibleBeacons(now time.Time) []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	result := []string{}
next:
	for a, t := range n.beacons {
		if now.Sub(t) > 40*time.Second {
			delete(n.beacons, a)
			continue
		}
		for _, self := range n.urls {
			if self == a {
				continue next
			}
		}
		result = append(result, a)
	}
	sort.Strings(result)
	return result
}
