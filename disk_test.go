package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, ro bool) (*disk, string) {
	t.Helper()
	dir, home := t.TempDir(), t.TempDir()
	d := openDisk(dir, "data", filepath.Join(home, "drop"), ro, home)
	t.Cleanup(func() { d.root.Close(); d.quick.Close() })
	return d, dir
}
func TestContainment(t *testing.T) {
	d, dir := fixture(t, false)
	for _, s := range []string{"../x", "d/../../x", "/absolute", "f//g", "./file", ".tofo-trash", "@/hidden", "a\\..\\b", "file:stream", "x/."} {
		if valid(s) {
			t.Fatalf("allowed %q", s)
		}
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(dir, "link")); e == nil {
		if d.available("link/data") {
			t.Fatal("followed link")
		}
	}
}
func TestAbortedUpload(t *testing.T) {
	d, dir := fixture(t, false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	data := make([]byte, 1048576)
	if d.ingest(ctx, "cancel", false, bytes.NewReader(data), int64(len(data)), nil, func(int64) { cancel() }) == nil {
		t.Fatal("cancellation ignored")
	}
	if d.ingest(t.Context(), "short", false, bytes.NewReader(data), int64(len(data)+1), nil, nil) == nil {
		t.Fatal("partial upload accepted")
	}
	if d.ingest(t.Context(), "bad", false, bytes.NewReader(data), int64(len(data)), func() string { return "invalid" }, nil) == nil {
		t.Fatal("digest ignored")
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
		t.Fatalf("residual files %v: %v", entries, e)
	}
}
func TestReadOnly(t *testing.T) {
	d, dir := fixture(t, true)
	if e := os.WriteFile(filepath.Join(dir, "test"), []byte("original"), 0600); e != nil {
		t.Fatal(e)
	}
	if d.change("delete", "test", "") == nil || d.change("mkdir", "new", "") == nil {
		t.Fatal("read-only share changed")
	}
	if d.ingest(t.Context(), "new", false, bytes.NewBufferString("copy"), 4, nil, nil) == nil {
		t.Fatal("wrote into read-only share")
	}
}

func TestLibraryViews(t *testing.T) {
	d, dir := fixture(t, false)
	for _, folder := range []string{"A/旅行", "B/旅行", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"A/旅行/a.jpg", "A/旅行/c.PNG", "B/旅行/a.jpg", "B/旅行/1.mp4", "B/旅行/notes.md", ".hidden/x.png", "root.gif"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := d.browse("", "photo", "folders", true, false)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, f := range rows.([]collection) {
		counts[f.Path] = f.Count
	}
	if len(counts) != 3 || counts["A/旅行"] != 2 || counts["B/旅行"] != 1 || counts[""] != 1 {
		t.Fatalf("wrong folder grouping %v", counts)
	}
	count := func(kind string, fresh bool) int {
		files, e := d.browse("", kind, "all", true, fresh)
		if e != nil {
			t.Fatal(e)
		}
		return len(files.([]item))
	}
	if count("photo", false) != 4 || count("media", false) != 1 || count("docs", false) != 1 {
		t.Fatal("unexpected category")
	}
	if err := os.WriteFile(filepath.Join(dir, "new.md"), []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	if count("docs", true) != 2 {
		t.Fatal("manual refresh missed external edit")
	}
	if err := d.change("delete", "new.md", ""); err != nil {
		t.Fatal(err)
	}
	if count("docs", false) != 1 {
		t.Fatal("cache retained deleted item")
	}
	if err := d.ingest(t.Context(), "hello.md", false, bytes.NewBufferString("test"), 4, nil, nil); err != nil {
		t.Fatal(err)
	}
	if count("docs", false) != 2 {
		t.Fatal("cache missed upload")
	}
}
