package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"time"
)

type observedBody struct {
	io.ReadCloser
	total *atomic.Int64
}

func (b observedBody) Read(p []byte) (int, error) {
	n, e := b.ReadCloser.Read(p)
	b.total.Add(int64(n))
	return n, e
}

type observedWriter struct {
	http.ResponseWriter
	total *atomic.Int64
}

func (b observedWriter) Write(p []byte) (int, error) {
	n, e := b.ResponseWriter.Write(p)
	b.total.Add(int64(n))
	return n, e
}
func (b observedWriter) Unwrap() http.ResponseWriter { return b.ResponseWriter }
func (b observedWriter) Flush()                      { http.NewResponseController(b.ResponseWriter).Flush() }

// The native bridge invokes these commands directly. No browser route grants control.
func (n *node) control(data string) string {
	var in struct{ Op string }
	if json.Unmarshal([]byte(data), &in) != nil {
		return "Error: 无效命令"
	}
	switch in.Op {
	case "health":
		ctx, cancel := context.WithTimeout(n.ctx, 2500*time.Millisecond)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", n.probeAddr+"/api/state", nil)
		resp, err := n.client(n.me).Do(req)
		if err != nil {
			return "Error: HTTPS"
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			return "Error: 状态检查失败"
		}
		n.acl.Lock()
		defer n.acl.Unlock()
		return fmt.Sprintf(`{"Pending":%d,"Last":%d}`, n.pendingAccessLocked(), n.lastRequest.Load())
	case "bind":
		n.acl.Lock()
		defer n.acl.Unlock()
		n.bootstrap = token()
		n.bootstrapUntil = time.Now().Unix() + 300
		return fmt.Sprintf(`{"Token":"%s"}`, n.bootstrap)
	}
	r := httptest.NewRequest("POST", "/native", strings.NewReader(data))
	w := httptest.NewRecorder()
	n.doorAPI(w, r, "door-"+in.Op, true)
	if w.Code != 200 {
		return "Error: " + strings.TrimSpace(w.Body.String())
	}
	if in.Op != "list" {
		return "{}"
	}
	return w.Body.String()
}
