package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type mountSpec struct {
	UID                         string
	Dir, Alias                  string
	ReadOnly, Disabled, NoIndex bool
	Exclude                     []string
}
type mountView struct {
	Upload            bool
	Alias             string
	Writable, Indexed bool
	Capacity          [2]uint64
}

func containsPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}

// Mounts have separate os.Root handles and indexes. Only the catalog and its
// lock are shared, so old trash entries and references survive alias changes.
func mountDisks(primary *disk, raw, quick, home string) *disk {
	if raw == "" {
		return primary
	}
	var specs []mountSpec
	must(json.Unmarshal([]byte(raw), &specs))
	if primary.root != nil {
		logFail("不能同时指定共享目录和目录列表")
	}
	for _, cfg := range specs {
		if cfg.Disabled {
			continue
		}
		if !filepath.IsAbs(cfg.Dir) || !component(cfg.Alias) || strings.HasPrefix(cfg.Alias, "@") {
			logFail("目录路径或别名无效")
		}
		d := openDisk(cfg.Dir, cfg.Alias, quick, cfg.ReadOnly, home)
		for _, prev := range primary.mounts {
			if strings.EqualFold(d.alias, prev.alias) || containsPath(prev.base, d.base) || containsPath(d.base, prev.base) ||
				(runtime.GOOS == "android" && (strings.HasPrefix(strings.ToLower(d.base)+"/", strings.ToLower(prev.base)+"/") || strings.HasPrefix(strings.ToLower(prev.base)+"/", strings.ToLower(d.base)+"/"))) {
				logFail("共享目录不能重叠或重名，请检查 " + cfg.Alias)
			}
		}
		d.mu = primary.mu
		d.data = primary.data
		d.skipIndex = cfg.NoIndex
		if runtime.GOOS == "android" {
			base := strings.ToLower(d.base)
			for _, s := range []string{"android/data", "android/obb"} {
				if strings.HasSuffix(base, "/"+s) || strings.Contains(base, "/"+s+"/") {
					logFail("无法共享 Android 受限目录")
				}
				if strings.HasSuffix(base, "/android") {
					d.exclude = append(d.exclude, strings.TrimPrefix(s, "android/"))
				} else {
					d.exclude = append(d.exclude, s)
				}
			}
		}
		for _, v := range cfg.Exclude {
			v = strings.Trim(strings.ReplaceAll(strings.TrimSpace(v), "\\", "/"), "/")
			if v == "" {
				continue
			}
			if !valid(v) {
				logFail("排除路径无效，请填写相对路径")
			}
			d.exclude = append(d.exclude, v)
		}
		primary.mounts = append(primary.mounts, d)
	}
	if len(primary.mounts) > 0 {
		primary.alias = "共享目录"
	}
	return primary
}
func (d *disk) forbidden(p string, ancestors bool) bool {
	for _, v := range d.exclude {
		if strings.EqualFold(p, v) || len(p) > len(v) && p[len(v)] == '/' && strings.EqualFold(p[:len(v)], v) ||
			ancestors && len(v) > len(p) && v[len(p)] == '/' && strings.EqualFold(v[:len(p)], p) {
			return true
		}
	}
	// A short DOS alias must not bypass a long-name exclusion.
	return runtime.GOOS == "windows" && len(d.exclude) > 0 && strings.Contains(p, "~")
}
func (d *disk) byBase(base string) *disk {
	if d.root != nil && base == d.base {
		return d
	}
	for _, m := range d.mounts {
		if m.base == base {
			return m
		}
	}
	return nil
}
func (d *disk) resolve(p string) (*disk, string) {
	if len(d.mounts) == 0 {
		return d, p
	}
	prefix, rel, _ := strings.Cut(p, "/")
	for _, m := range d.mounts {
		if prefix == m.alias {
			return m, rel
		}
	}
	return nil, ""
}
func (d *disk) source(p string) (*os.File, item, error) {
	if strings.HasPrefix(p, "@/") {
		return d.open(p)
	}
	m, rel := d.resolve(p)
	if m == nil || !valid(rel) {
		return nil, item{}, fs.ErrPermission
	}
	return m.open(rel)
}
func (d *disk) describe(access string) ([]mountView, bool) {
	out := []mountView{}
	canWrite := false
	if access == "quick" {
		return out, false
	}
	for _, m := range d.mounts {
		w := access == "write" && !m.ro
		canWrite = canWrite || w
		out = append(out, mountView{false, m.alias, w, !m.skipIndex, capacity(m.base)})
	}
	return out, canWrite
}
func (d *disk) virtualList(w http.ResponseWriter, r *http.Request, scan bool) {
	q := r.URL.Query()
	var files = []item{}
	var folders = []collection{}
	for _, m := range d.mounts {
		if !scan {
			files = append(files, item{Name: m.alias, Path: m.alias, Dir: true, Mount: true, ReadOnly: m.ro})
			continue
		}
		if m.skipIndex {
			continue
		}
		v, e := m.browse("", q.Get("kind"), q.Get("mode"), true, q.Get("fresh") == "1")
		if e != nil {
			continue
		}
		switch rows := v.(type) {
		case []collection:
			for _, c := range rows {
				if c.Path == "" {
					c.Path = m.alias
				} else {
					c.Path = m.alias + "/" + c.Path
				}
				if c.Cover != "" {
					c.Cover = m.alias + "/" + c.Cover
				}
				folders = append(folders, c)
			}
		case []item:
			for _, x := range rows {
				x.Path = m.alias + "/" + x.Path
				files = append(files, x)
			}
		}
	}
	if scan && q.Get("mode") == "folders" && q.Get("kind") != "" {
		reply(w, folders)
	} else {
		reply(w, files)
	}
}
func (d *disk) routeDisk(w http.ResponseWriter, r *http.Request, op string, writer bool) {
	if len(d.mounts) == 0 {
		d.serve(w, r, op, writer)
		return
	}
	q := r.URL.Query()
	p, to := q.Get("path"), q.Get("to")
	switch op {
	case "quick", "drop", "trash", "withdraw":
		d.serve(w, r, op, writer)
		return
	case "file", "thumb":
		if strings.HasPrefix(p, "@/") {
			d.serve(w, r, op, writer)
			return
		}
	case "list", "scan":
		if r.Method == "GET" && p == "" {
			d.virtualList(w, r, op == "scan")
			return
		}
	}
	m, rel := d.resolve(p)
	if op == "restore" {
		d.mu.Lock()
		entry := d.data.Trash[p]
		d.mu.Unlock()
		m = d.byBase(entry.Root)
		rel = p
	}
	if m == nil || rel == "" && op != "list" && op != "scan" {
		bad(w, "请先选择共享目录")
		return
	}
	if to != "" {
		dst, target := d.resolve(to)
		if dst != m || target == "" {
			bad(w, "跨共享目录请使用复制到设备")
			return
		}
		q.Set("to", target)
	}
	q.Set("path", rel)
	r.URL.RawQuery = q.Encode()
	if op == "list" || op == "scan" {
		if r.Method != "GET" || op == "scan" && m.skipIndex {
			denied(w)
			return
		}
		rows, e := m.list(rel, op == "scan")
		if e != nil {
			bad(w, "目录不可用")
			return
		}
		for i := range rows {
			rows[i].Path = m.alias + "/" + rows[i].Path
		}
		reply(w, rows)
		return
	}
	m.serve(w, r, op, writer)
}
