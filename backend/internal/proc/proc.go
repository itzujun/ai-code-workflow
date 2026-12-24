// Package proc 提供子进程控制。
package proc

import (
	"os/exec"
	"syscall"
	"time"
)

// KillGroupOnCancel 让 cmd 在上下文取消时终止整个进程组，包括它启动的子进程。
func KillGroupOnCancel(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
}
