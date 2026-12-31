package main

import (
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The snapshot contains metadata only. File and thumbnail requests always reopen
// through the current share and run normal permission checks.
type library struct {
	mu         sync.Mutex
	generation atomic.Uint64
	built      uint64
	expires    time.Time
	rows       []item
}

func (d *disk) snapshot(fresh bool) ([]item, error) {
	l := &d.index
	l.mu.Lock()
	defer l.mu.Unlock()
	version := l.generation.Load()
	if fresh || version != l.built || time.Now().After(l.expires) {
		rows, err := d.list("", true)
		if err != nil {
			return nil, err
		}
		l.rows, l.built, l.expires = rows, version, time.Now().Add(30*time.Second)
	}
	return l.rows, nil
}
func class(name string) string {
	ext := strings.ToLower(path.Ext(name))
	switch strings.SplitN(media[ext], "/", 2)[0] {
	case "image":
		return "photo"
	case "audio", "video":
		return "media"
	}
	switch ext {
	case ".md", ".markdown", ".txt", ".yaml", ".yml", ".css", ".js", ".ts", ".json", ".csv", ".log", ".xml", ".html", ".ini", ".go", ".py", ".rs", ".java", ".pdf":
		return "docs"
	}
	return ""
}

type collection struct {
	Name, Path, Cover string
	Count             int
	Time, Size        int64
}

func (d *disk) browse(dir, kind, mode string, deep, fresh bool) (any, error) {
	if !deep || dir != "" {
		return d.list(dir, deep)
	}
	all, err := d.snapshot(fresh)
	if err != nil || kind == "" {
		return all, err
	}
	folders := []collection{}
	files := []item{}
	byPath := map[string]int{}
	for _, f := range all {
		if class(f.Name) != kind {
			continue
		}
		if mode != "folders" {
			files = append(files, f)
			continue
		}
		parent := path.Dir(f.Path)
		title := path.Base(parent)
		if parent == "." {
			parent = ""
			title = d.alias
		}
		i, found := byPath[parent]
		if !found {
			i = len(folders)
			byPath[parent] = i
			folders = append(folders, collection{Name: title, Path: parent})
		}
		group := &folders[i]
		group.Count++
		group.Size += f.Size
		if group.Cover == "" && kind == "media" && strings.HasPrefix(media[strings.ToLower(path.Ext(f.Name))], "video/") {
			group.Cover = f.Path
		}
		if group.Count == 1 || f.Time > group.Time {
			group.Time = f.Time
			if kind == "photo" || kind == "media" && strings.HasPrefix(media[strings.ToLower(path.Ext(f.Name))], "video/") {
				group.Cover = f.Path
			}
		}
	}
	if mode == "folders" {
		return folders, nil
	}
	return files, nil
}

type thumbKey struct {
	Path           string
	Modified, Size int64
}
type thumbCache struct {
	sync.Mutex
	bytes int
	data  map[thumbKey][]byte
}

func (c *thumbCache) get(key thumbKey) []byte {
	c.Lock()
	defer c.Unlock()
	return c.data[key]
}
func (c *thumbCache) put(key thumbKey, b []byte) {
	c.Lock()
	defer c.Unlock()
	if c.data == nil {
		c.data = make(map[thumbKey][]byte)
	}
	if _, ok := c.data[key]; ok {
		return
	}
	for k, v := range c.data {
		if c.bytes+len(b) <= 12<<20 && len(c.data) < 512 {
			break
		}
		c.bytes -= len(v)
		delete(c.data, k)
	}
	c.data[key] = b
	c.bytes += len(b)
}
