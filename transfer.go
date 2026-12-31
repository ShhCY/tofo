package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// The initiating browser can close after the destination accepts the task.
// The source validates both the requesting operator and the receiving peer.
type ticket struct {
	Path, To, Operator string
	Until              time.Time
}
type task struct {
	ID, Name, Status string
	Done, Size       int64
	Created          int64
	operator         string
	cancel           context.CancelFunc
}

func (n *node) taskList(w http.ResponseWriter, caller string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	rows := []task{}
	for _, t := range n.tasks {
		if t.operator == caller {
			rows = append(rows, *t)
		}
	}
	reply(w, rows)
}
func (n *node) transfer(w http.ResponseWriter, r *http.Request, op, caller string) bool {
	q := r.URL.Query()
	p := q.Get("path")
	switch op {
	case "cancel":
		n.mu.Lock()
		t := n.tasks[p]
		if t != nil && t.operator == caller {
			t.cancel()
		}
		n.mu.Unlock()
		reply(w, true)
	case "grant":
		dest := q.Get("dest")
		if _, ok := n.get(dest); !ok && dest != n.me.ID {
			bad(w, "请先让来源和目标设备直接配对")
			return true
		}
		n.store.mu.Lock()
		f, _, e := n.store.source(p)
		n.store.mu.Unlock()
		if e != nil {
			bad(w, "文件不可用")
			return true
		}
		f.Close()
		k := token()
		n.mu.Lock()
		for id, t := range n.tickets {
			if time.Now().After(t.Until) {
				delete(n.tickets, id)
			}
		}
		n.tickets[k] = ticket{p, dest, caller, time.Now().Add(5 * time.Minute)}
		n.mu.Unlock()
		reply(w, k)
	case "copy":
		target := q.Get("to")
		source := q.Get("source")
		dst, rel := n.store.resolve(target)
		if dst == nil || !valid(rel) || dst.root == nil || dst.ro || dst.forbidden(rel, true) {
			bad(w, "目标目录不可写")
			return true
		}
		ctx, cancel := context.WithCancel(context.Background())
		t := &task{ID: token(), Name: target, operator: caller, cancel: cancel, Status: "准备中", Created: time.Now().UnixMilli()}
		n.mu.Lock()
		active := 0
		for id, job := range n.tasks {
			if job.Status == "复制中" || job.Status == "准备中" {
				active++
			} else if job.Created < time.Now().Add(-24*time.Hour).UnixMilli() {
				delete(n.tasks, id)
			}
		}
		if active >= 6 {
			n.mu.Unlock()
			cancel()
			bad(w, "正在执行的任务过多，请稍后再试")
			return true
		}
		n.tasks[t.ID] = t
		n.mu.Unlock()
		go func() {
			defer cancel()
			e := n.run(ctx, t, source, q.Get("ticket"))
			n.mu.Lock()
			defer n.mu.Unlock()
			switch {
			case e == nil:
				t.Status = "已完成"
			case ctx.Err() != nil:
				t.Status = "已取消"
			default:
				t.Status = e.Error()
			}
		}()
		reply(w, t.ID)
	default:
		return false
	}
	return true
}
func (n *node) redeem(key, caller string) (*os.File, item, error) {
	n.mu.Lock()
	tk := n.tickets[key]
	if tk.To == caller {
		delete(n.tickets, key)
	}
	n.mu.Unlock()
	if tk.To != caller || time.Now().After(tk.Until) {
		return nil, item{}, errors.New("凭证无效")
	}
	for _, id := range []string{caller, tk.Operator} {
		if id == n.me.ID {
			continue
		}
		p, ok := n.get(id)
		if !ok || p.Access == "quick" && !strings.HasPrefix(tk.Path, "@/") {
			return nil, item{}, errors.New("未授权")
		}
	}
	n.store.mu.Lock()
	defer n.store.mu.Unlock()
	return n.store.source(tk.Path)
}
func (n *node) sendCopy(w http.ResponseWriter, r *http.Request, caller string) {
	f, it, e := n.redeem(r.URL.Query().Get("ticket"), caller)
	if e != nil {
		denied(w)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Trailer", "Tofo-Hash")
	info, _ := json.Marshal(it.Size)
	w.Header().Set("Tofo-Length", string(info))
	hash := sha256.New()
	if written, e := io.Copy(io.MultiWriter(w, hash), f); e == nil && written == it.Size {
		w.Header().Set("Tofo-Hash", hex.EncodeToString(hash.Sum(nil)))
	}
}
func (n *node) run(ctx context.Context, t *task, source, key string) error {
	var src io.ReadCloser
	var size int64
	var checksum func() string
	if source == n.me.ID {
		f, it, e := n.redeem(key, n.me.ID)
		if e != nil {
			return e
		}
		hash := sha256.New()
		src = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(f, hash), f}
		size = it.Size
		checksum = func() string { return hex.EncodeToString(hash.Sum(nil)) }
	} else {
		res, e := n.fetch(ctx, source, "/api/stream?ticket="+url.QueryEscape(key))
		if e != nil {
			return e
		}
		if json.Unmarshal([]byte(res.Header.Get("Tofo-Length")), &size) != nil {
			res.Body.Close()
			return errors.New("文件信息无效")
		}
		src = res.Body
		checksum = func() string { return res.Trailer.Get("Tofo-Hash") }
	}
	defer src.Close()
	n.mu.Lock()
	t.Size = size
	t.Status = "复制中"
	n.mu.Unlock()
	dest, rel := n.store.resolve(t.Name)
	return dest.ingest(ctx, rel, false, src, size, checksum, func(count int64) { n.mu.Lock(); t.Done += count; n.mu.Unlock() })
}
