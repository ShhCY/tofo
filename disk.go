package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type item struct {
	Name, Path string
	Dir        bool
	Size, Time int64
	Ref        bool
	Mount      bool   `json:",omitempty"`
	ReadOnly   bool   `json:",omitempty"`
	Original   string `json:",omitempty"`
}
type share struct {
	Item     item
	File     string
	Root     string
	Modified int64
}
type catalog struct {
	Drops map[string]share
	Trash map[string]share
}
type disk struct {
	resource                string
	mounts                  []*disk
	exclude                 []string
	skipIndex               bool
	index                   library
	thumbs                  thumbCache
	mu                      *sync.Mutex
	root, quick             *os.Root
	base, drop, alias, file string
	ro                      bool
	data                    catalog
}

func openDisk(dir, alias, quick string, ro bool, home string) *disk {
	d := &disk{mu: &sync.Mutex{}, base: dir, alias: alias, drop: quick, ro: ro, file: filepath.Join(home, "library.json"), data: catalog{map[string]share{}, map[string]share{}}}
	if dir != "" {
		root, e := filepath.EvalSymlinks(dir)
		must(e)
		abs, e := filepath.Abs(root)
		must(e)
		privateRoot, e := filepath.EvalSymlinks(home)
		must(e)
		private, e := filepath.Abs(privateRoot)
		must(e)
		if rel, e := filepath.Rel(abs, private); e == nil && filepath.IsLocal(rel) {
			logFail("共享目录不可包含应用私有数据")
		}
		d.base = abs
		d.root, e = os.OpenRoot(abs)
		must(e)
	}
	must(os.MkdirAll(quick, 0700))
	var e error
	d.quick, e = os.OpenRoot(quick)
	must(e)
	readJSON(d.file, &d.data)
	return d
}
func logFail(s string)      { must(errors.New(s)) }
func (d *disk) save() error { return persist(d.file, d.data) }
func component(s string) bool {
	return len(s) > 0 && len(s) <= 255 && !strings.HasPrefix(s, ".") && strings.TrimSpace(s) == s && !strings.HasSuffix(s, ".") && !strings.ContainsAny(s, "/\\:*?\"<>|") && strings.IndexFunc(s, func(r rune) bool { return r < 32 }) < 0
}
func valid(p string) bool {
	if len(p) > 4096 || !fs.ValidPath(p) || strings.HasPrefix(p, "@/") || p == "@" {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if !component(s) {
			return false
		}
	}
	return true
}
func (d *disk) stat(p string) (fs.FileInfo, error) {
	if d.root == nil {
		return nil, fs.ErrNotExist
	}
	if p == "." {
		return d.root.Stat(".")
	}
	if !valid(p) || d.forbidden(p, false) {
		return nil, fs.ErrPermission
	}
	var st fs.FileInfo
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == '/' {
			var err error
			st, err = d.root.Lstat(p[:i])
			if err != nil {
				return nil, err
			}
			if !st.IsDir() && !st.Mode().IsRegular() {
				return nil, fs.ErrPermission
			}
		}
	}
	return st, nil
}
func (d *disk) available(p string) bool {
	if !valid(p) || d.forbidden(p, true) {
		return false
	}
	s, e := d.stat(path.Dir(p))
	if e != nil || !s.IsDir() {
		return false
	}
	_, e = d.root.Lstat(p)
	return errors.Is(e, fs.ErrNotExist)
}
func entry(p string, st fs.FileInfo) item {
	return item{Name: path.Base(p), Path: p, Dir: st.IsDir(), Size: st.Size(), Time: st.ModTime().UnixMilli()}
}
func (d *disk) list(dir string, deep bool) ([]item, error) {
	out := []item{}
	if d.root == nil && deep {
		return out, nil
	}
	if dir == "" {
		dir = "."
	}
	if st, err := d.stat(dir); err != nil || !st.IsDir() {
		return nil, fs.ErrInvalid
	}
	queue := []string{dir}
	for len(queue) > 0 && len(out) < 10000 {
		cur := queue[0]
		queue = queue[1:]
		f, e := d.root.Open(cur)
		if e != nil {
			if cur == dir {
				return nil, e
			}
			continue
		}
		names, e := f.Readdirnames(-1)
		f.Close()
		if e != nil {
			continue
		}
		// Resolve the parent once, then stat only immediate children.
		parent, e := d.root.OpenRoot(cur)
		if e != nil {
			continue
		}
		for _, name := range names {
			if !component(name) || name == "@" && cur == "." {
				continue
			}
			p := path.Join(cur, name)
			if d.forbidden(p, false) {
				continue
			}
			st, e := parent.Lstat(name)
			if e != nil || (!st.IsDir() && !st.Mode().IsRegular()) {
				continue
			}
			if deep && st.IsDir() {
				queue = append(queue, p)
				continue
			}
			out = append(out, entry(p, st))
		}
		parent.Close()
	}
	return out, nil
}
func (d *disk) open(p string) (*os.File, item, error) {
	var it item
	var root *os.Root
	var file string
	if strings.HasPrefix(p, "@/") {
		x, ok := d.data.Drops[p]
		if !ok {
			return nil, it, fs.ErrNotExist
		}
		it = x.Item
		root = d.quick
		file = x.File
		if it.Ref {
			m := d.byBase(x.Root)
			if m == nil {
				return nil, it, fs.ErrPermission
			}
			st, err := m.stat(file)
			if err != nil || st.ModTime().UnixNano() != x.Modified || st.Size() != it.Size {
				return nil, it, fs.ErrNotExist
			}
			root = m.root
		} else if d.drop != x.Root {
			return nil, it, fs.ErrNotExist
		}
	} else {
		st, e := d.stat(p)
		if e != nil || st.IsDir() {
			return nil, it, fs.ErrNotExist
		}
		root = d.root
		file = p
		it = entry(p, st)
	}
	f, e := root.Open(file)
	return f, it, e
}

var media = map[string]string{
	".mkv": "video/x-matroska", ".avi": "video/x-msvideo", ".tsvideo": "video/mp2t", ".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".m4v": "video/mp4", ".ogv": "video/ogg",
	".avif": "image/avif", ".webp": "image/webp", ".gif": "image/gif", ".bmp": "image/bmp", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".flac": "audio/flac",
}
var decoding = make(chan struct{}, 2)

func (d *disk) serveContent(w http.ResponseWriter, r *http.Request, f *os.File, it item, thumb bool) {
	defer f.Close()
	typ := media[strings.ToLower(path.Ext(it.Name))]
	if thumb && strings.HasPrefix(typ, "image/") {
		st, err := f.Stat()
		if err != nil {
			http.Error(w, "读取失败", 404)
			return
		}
		key := thumbKey{it.Path, st.ModTime().UnixNano(), st.Size()}
		if b := d.thumbs.get(key); b != nil {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write(b)
			return
		}
		select {
		case decoding <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		defer func() { <-decoding }()
		c, _, err := image.DecodeConfig(f)
		f.Seek(0, 0)
		if err == nil && c.Width > 0 && c.Height > 0 && int64(c.Width)*int64(c.Height) <= 24000000 {
			img, _, err := image.Decode(f)
			if err == nil {
				ratio := float64(min(max(c.Width, c.Height), 400)) / float64(max(c.Width, c.Height))
				dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(c.Width)*ratio)), max(1, int(float64(c.Height)*ratio))))
				draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
				w.Header().Set("Content-Type", "image/jpeg")
				var buf bytes.Buffer
				if jpeg.Encode(&buf, dst, nil) == nil {
					d.thumbs.put(key, buf.Bytes())
					w.Write(buf.Bytes())
				}
				return
			}
		}
		f.Seek(0, 0)
	}
	if typ == "" || r.URL.Query().Get("dl") != "" {
		typ = "application/octet-stream"
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(it.Name))
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(w, r, it.Name, time.Time{}, f)
}
func (d *disk) serve(w http.ResponseWriter, r *http.Request, op string, writer bool) {
	q := r.URL.Query()
	p := q.Get("path")
	if r.Method == "GET" {
		d.mu.Lock()
		switch op {
		case "file", "thumb":
			f, it, e := d.open(p)
			d.mu.Unlock()
			if e != nil {
				http.Error(w, "文件不可用或已撤回", 404)
				return
			}
			d.serveContent(w, r, f, it, op == "thumb")
			return
		case "list", "scan":
			d.mu.Unlock()
			rows, e := d.browse(p, q.Get("kind"), q.Get("mode"), op == "scan", q.Get("fresh") == "1")
			if e != nil {
				bad(w, "目录不可用")
				return
			}
			reply(w, rows)
			return
		case "trash", "quick":
			rows := []item{}
			if op == "quick" {
				for _, x := range d.data.Drops {
					m := d.byBase(x.Root)
					if x.Item.Ref && m != nil && !m.forbidden(x.File, false) || !x.Item.Ref && x.Root == d.drop {
						rows = append(rows, x.Item)
					}
				}
			} else if writer && !d.ro {
				for _, x := range d.data.Trash {
					if m := d.byBase(x.Root); m != nil && !m.ro && !m.forbidden(x.Item.Original, true) {
						it := x.Item
						if len(d.mounts) > 0 {
							it.Original = m.alias + "/" + it.Original
						}
						rows = append(rows, it)
					}
				}
			}
			d.mu.Unlock()
			reply(w, rows)
			return
		}
		d.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if !writer {
		denied(w)
		return
	}
	if op == "upload" || op == "drop" {
		if err := d.ingest(r.Context(), p, op == "drop", r.Body, r.ContentLength, nil, nil); err != nil {
			bad(w, err.Error())
			return
		}
		reply(w, true)
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if e := d.change(op, p, q.Get("to")); e != nil {
		bad(w, e.Error())
		return
	}
	reply(w, true)
}
func (d *disk) change(op, p, to string) error {
	defer d.index.generation.Add(1)
	conflict := errors.New("名称无效、目标已存在或不可写")
	missing := errors.New("内容已变化，请刷新")
	fail := errors.New("操作失败，请检查存储权限和文件占用")
	switch op {
	case "publish":
		st, e := d.stat(p)
		if e != nil || st.IsDir() {
			return missing
		}
		it := entry(p, st)
		it.Path = "@/" + token()
		it.Ref = true
		it.Time = time.Now().UnixMilli()
		d.data.Drops[it.Path] = share{it, p, d.base, st.ModTime().UnixNano()}
		if d.save() != nil {
			delete(d.data.Drops, it.Path)
			return fail
		}
		return nil
	case "withdraw":
		x, ok := d.data.Drops[p]
		if !ok {
			return missing
		}
		delete(d.data.Drops, p)
		if e := d.save(); e != nil {
			d.data.Drops[p] = x
			return fail
		}
		if !x.Item.Ref && x.Root == d.drop {
			d.quick.Remove(x.File)
		}
		return nil
	}
	if d.root == nil || d.ro {
		return errors.New("目录未共享或为只读")
	}
	switch op {
	case "mkdir":
		if !d.available(p) || d.root.Mkdir(p, 0700) != nil {
			return conflict
		}
	case "move":
		if _, e := d.stat(p); e != nil || !valid(p) || d.forbidden(p, true) {
			return missing
		}
		if !d.available(to) || strings.HasPrefix(to, p+"/") {
			return conflict
		}
		if d.root.Rename(p, to) != nil {
			return fail
		}
	case "delete":
		st, e := d.stat(p)
		if e != nil || !valid(p) || d.forbidden(p, true) {
			return missing
		}
		id := token()
		trash := ".tofo-trash-" + id
		if d.root.Mkdir(trash, 0700) != nil {
			return fail
		}
		file := trash + "/" + path.Base(p)
		it := entry(p, st)
		it.Path = id
		it.Time = time.Now().UnixMilli()
		it.Original = p
		d.data.Trash[id] = share{it, file, d.base, 0}
		if d.save() != nil || d.root.Rename(p, file) != nil {
			delete(d.data.Trash, id)
			d.save()
			d.root.Remove(trash)
			return fail
		}
	case "restore":
		x, ok := d.data.Trash[p]
		if !ok || x.Root != d.base || d.forbidden(x.Item.Original, true) {
			return missing
		}
		if to == "" {
			to = x.Item.Original
		}
		if !d.available(to) {
			return conflict
		}
		if d.root.Rename(x.File, to) != nil {
			return fail
		}
		d.root.Remove(path.Dir(x.File))
		delete(d.data.Trash, p)
		return d.save()
	default:
		return fail
	}
	return nil
}

// Keep partial uploads invisible and verify a completed copy before publishing it.
func (d *disk) ingest(ctx context.Context, p string, drop bool, src io.Reader, size int64, expected func() string, progress func(int64)) error {
	root := d.root
	dest := p
	if drop {
		if !component(p) {
			return errors.New("文件名无效")
		}
		root = d.quick
		dest = ".tofo-" + token()
	} else {
		d.mu.Lock()
		ok := root != nil && !d.ro && d.available(dest)
		d.mu.Unlock()
		if !ok {
			return errors.New("目标已存在或不可写")
		}
	}
	tmp := ".tofo-part-" + token()
	f, e := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("无法创建临时文件")
	}
	defer root.Remove(tmp)
	hash := sha256.New()
	count, e := io.Copy(io.MultiWriter(f, hash), &reader{ctx, src, progress})
	closeErr := f.Close()
	if e != nil || closeErr != nil || ctx.Err() != nil || size >= 0 && count != size {
		return errors.New("传输中断或空间不足")
	}
	if expected != nil && expected() != hex.EncodeToString(hash.Sum(nil)) {
		return errors.New("文件已变化，完整性校验失败")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !drop && !d.available(dest) {
		return errors.New("同名文件已存在")
	}
	if root.Rename(tmp, dest) != nil {
		return errors.New("保存失败")
	}
	if !drop {
		d.index.generation.Add(1)
	}
	if drop {
		it := item{Name: p, Path: "@/" + token(), Size: count, Time: time.Now().UnixMilli()}
		d.data.Drops[it.Path] = share{it, dest, d.drop, 0}
		if d.save() != nil {
			delete(d.data.Drops, it.Path)
			root.Remove(dest)
			return errors.New("保存失败")
		}
	}
	return nil
}

type reader struct {
	ctx      context.Context
	src      io.Reader
	progress func(int64)
}

func (r *reader) Read(b []byte) (int, error) {
	if r.ctx.Err() != nil {
		return 0, r.ctx.Err()
	}
	n, e := r.src.Read(b)
	if r.progress != nil {
		r.progress(int64(n))
	}
	return n, e
}
