package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type videoInfo struct {
	Duration float64
	Codec    string
	Poster   []byte
}
type videoCache struct {
	sync.Mutex
	data map[thumbKey]videoInfo
}

var frameRequests = make(chan string)
var frames sync.Map
var thumbnails = make(chan struct{}, 2)
var encoders = make(chan struct{}, 2)

func acceptFrame(line string) {
	parts := strings.SplitN(line, " ", 5)
	if len(parts) != 5 {
		return
	}
	ch, ok := frames.LoadAndDelete(parts[1])
	if !ok {
		return
	}
	ms, _ := strconv.ParseFloat(parts[2], 64)
	jpg, _ := base64.StdEncoding.DecodeString(parts[4])
	ch.(chan videoInfo) <- videoInfo{ms / 1000, parts[3], jpg}
}
func nativeFrame(ctx context.Context, file string) videoInfo {
	id := token()
	ch := make(chan videoInfo, 1)
	frames.Store(id, ch)
	defer frames.Delete(id)
	select {
	case frameRequests <- "THUMB " + id + " " + base64.StdEncoding.EncodeToString([]byte(file)):
	case <-ctx.Done():
		return videoInfo{}
	}
	select {
	case result := <-ch:
		return result
	case <-ctx.Done():
		return videoInfo{}
	}
}
func tool(name string) string {
	if runtime.GOOS == "windows" {
		exe, _ := os.Executable()
		return filepath.Join(filepath.Dir(exe), "media", name+".exe")
	}
	return name
}
func mediaCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, tool(name), args...)
	hideMedia(cmd)
	cmd.WaitDelay = 2 * time.Second
	return cmd
}
func inputArgs(source string) []string {
	return []string{"-protocol_whitelist", "http,tcp", "-format_whitelist", "mov,matroska,webm,avi,mpegts,mpeg,flv,asf", "-rw_timeout", "12000000", "-i", source}
}

// Expose exactly one pre-authorized file to FFmpeg for the lifetime of a job.
// This lets the demuxer seek to the end of a remote MP4 without a full download.
func (n *node) videoReader(ctx context.Context, p *peer, path string) (string, func(), error) {
	if path == "" {
		return "", nil, errors.New("未指定视频")
	}
	var file *os.File
	var err error
	if p == nil {
		n.store.mu.Lock()
		file, _, err = n.store.source(path)
		n.store.mu.Unlock()
		if err != nil {
			return "", nil, err
		}
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		if file != nil {
			file.Close()
		}
		return "", nil, e
	}
	key := "/" + token() + "/input"
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != key || r.Method != "GET" {
			denied(w)
			return
		}
		if file != nil {
			st, e := file.Stat()
			if e != nil {
				denied(w)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeContent(w, r, "input", time.Time{}, io.NewSectionReader(file, 0, st.Size()))
			return
		}
		current, ok := n.get(p.ID)
		if !ok {
			denied(w)
			return
		}
		request, _ := http.NewRequestWithContext(ctx, "GET", current.Addr+"/api/file?path="+url.QueryEscape(path), nil)
		request.Header.Set("X-Tofo-Peer", "1")
		if v := r.Header.Get("Range"); v != "" {
			request.Header.Set("Range", v)
		}
		res, e := n.client(current).Do(request)
		if e != nil {
			http.Error(w, "offline", 502)
			return
		}
		defer res.Body.Close()
		for _, key := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "Content-Type"} {
			if v := res.Header.Get(key); v != "" {
				w.Header().Set(key, v)
			}
		}
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	})}
	go srv.Serve(ln)
	return "http://" + ln.Addr().String() + key, func() {
		srv.Close()
		if file != nil {
			file.Close()
		}
	}, nil
}
func probeVideo(ctx context.Context, src string) videoInfo {
	args := []string{"-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name:format=duration", "-of", "json"}
	out, e := mediaCommand(ctx, "ffprobe", append(args, inputArgs(src)...)...).Output()
	var metadata struct {
		Streams []struct {
			Codec string `json:"codec_name"`
		}
		Format struct{ Duration string }
	}
	if e != nil || json.Unmarshal(out, &metadata) != nil || len(metadata.Streams) == 0 {
		return videoInfo{}
	}
	sec, _ := strconv.ParseFloat(metadata.Format.Duration, 64)
	if !(sec > 0 && sec <= 604800) {
		sec = 0
	}
	return videoInfo{Duration: sec, Codec: metadata.Streams[0].Codec}
}
func posterFrame(ctx context.Context, src string) videoInfo {
	info := probeVideo(ctx, src)
	if info.Codec == "" {
		return info
	}
	for _, fraction := range []float64{0.1, 0} {
		args := []string{"-nostdin", "-loglevel", "error", "-ss", fmt.Sprintf("%.3f", info.Duration*fraction), "-threads", "2"}
		args = append(args, inputArgs(src)...)
		args = append(args, "-an", "-frames:v", "1", "-vf", "scale=448:448:force_original_aspect_ratio=decrease", "-threads", "1", "-f", "image2pipe", "-c:v", "mjpeg", "pipe:1")
		jpg, e := mediaCommand(ctx, "ffmpeg", args...).Output()
		if e == nil && len(jpg) > 0 {
			info.Poster = jpg
			break
		}
	}
	return info
}
func (n *node) poster(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	n.store.mu.Lock()
	f, it, err := n.store.source(path)
	n.store.mu.Unlock()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	if class(it.Name) != "media" {
		bad(w, "仅支持影音")
		return
	}
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	key := thumbKey{path, st.ModTime().UnixNano(), st.Size()}
	c := &n.videos
	c.Lock()
	cached, ok := c.data[key]
	c.Unlock()
	if ok {
		reply(w, cached)
		return
	}
	select {
	case thumbnails <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	defer func() { <-thumbnails }()
	ctx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
	defer cancel()
	var value videoInfo
	if runtime.GOOS == "android" {
		value = nativeFrame(ctx, f.Name())
	} else {
		src, close, e := n.videoReader(ctx, nil, path)
		if e != nil {
			bad(w, "视频不可用")
			return
		}
		defer close()
		value = posterFrame(ctx, src)
	}
	if value.Duration > 0 || len(value.Poster) > 0 {
		c.Lock()
		if c.data == nil {
			c.data = map[thumbKey]videoInfo{}
		}
		if len(c.data) >= 128 {
			for k := range c.data {
				delete(c.data, k)
				break
			}
		}
		c.data[key] = value
		c.Unlock()
	}
	reply(w, value)
}

const segmentSeconds = 4

func (n *node) compatible(w http.ResponseWriter, r *http.Request, p *peer) {
	if runtime.GOOS == "android" {
		http.Error(w, "请从 Windows 客户端打开工作区播放该视频", 501)
		return
	}
	q := r.URL.Query()
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	select {
	case encoders <- struct{}{}:
	case <-ctx.Done():
		http.Error(w, "转码繁忙", 503)
		return
	}
	defer func() { <-encoders }()
	src, close, err := n.videoReader(ctx, p, q.Get("path"))
	if err != nil {
		bad(w, "视频不可用")
		return
	}
	defer close()
	if !q.Has("segment") {
		meta := probeVideo(ctx, src)
		if meta.Duration <= 0 {
			bad(w, "无法读取视频时长")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:4\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n")
		for i := 0; float64(i*segmentSeconds) < meta.Duration; i++ {
			q.Set("segment", strconv.Itoa(i))
			fmt.Fprintf(w, "#EXTINF:%.6f,\n/api/compat?%s\n", math.Min(segmentSeconds, meta.Duration-float64(i*segmentSeconds)), q.Encode())
		}
		fmt.Fprint(w, "#EXT-X-ENDLIST\n")
		return
	}
	seg, e := strconv.Atoi(q.Get("segment"))
	if e != nil || seg < 0 || seg > 151200 {
		bad(w, "片段编号错误")
		return
	}
	start := strconv.Itoa(seg * segmentSeconds)
	args := []string{"-nostdin", "-loglevel", "error", "-ss", start, "-threads", "3"}
	args = append(args, inputArgs(src)...)
	args = append(args, "-t", "4", "-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=w='min(1920,iw)':h='min(1080,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2,format=yuv420p", "-c:v", "libx264", "-preset", "ultrafast", "-threads", "3", "-crf", "23", "-maxrate", "6M", "-bufsize", "8M", "-c:a", "aac", "-ac", "2", "-b:a", "128k", "-output_ts_offset", start, "-muxdelay", "0", "-f", "mpegts", "pipe:1")
	var buf bytes.Buffer
	cmd := mediaCommand(ctx, "ffmpeg", args...)
	cmd.Stdout = &buf
	if err := cmd.Run(); err != nil || buf.Len() == 0 {
		bad(w, "转码未完成，请检查来源和 FFmpeg")
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Write(buf.Bytes())
}
