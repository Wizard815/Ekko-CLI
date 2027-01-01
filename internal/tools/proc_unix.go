//go:build !windows

package tools

import (
	"os"
	"os/exec"
	"syscall"
)

// ownGroup puts the command in its own process group so a stop reaches its children.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// soleOwn says a file is this user's and has one name, so a new file can take its place.
func soleOwn(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && sys.Nlink == 1 && int(sys.Uid) == os.Geteuid() && int(sys.Gid) == os.Getegid()
}
