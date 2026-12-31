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
