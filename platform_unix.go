//go:build !windows

package main

import "os/exec"
import "golang.org/x/sys/unix"

func launch() {}
func capacity(path string) [2]uint64 {
	var s unix.Statfs_t
	if path == "" || unix.Statfs(path, &s) != nil {
		return [2]uint64{}
	}
	return [2]uint64{s.Bavail * uint64(s.Bsize), s.Blocks * uint64(s.Bsize)}
}

func hideMedia(cmd *exec.Cmd) {}
