package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Tracker 把运行中的子进程记录到目录中。后端被强制结束时子进程可能继续运行，
// 下次启动时据此终止它们，避免旧任务继续修改代码和消耗 token。Dir 为空时不记录。
type Tracker struct{ Dir string }

// Add 记录已启动的进程，返回结束后清除记录的函数。cmd 必须使用独立的进程组。
func (t Tracker) Add(cmd *exec.Cmd) func() {
	if t.Dir == "" {
		return func() {}
	}
	path := filepath.Join(t.Dir, strconv.Itoa(cmd.Process.Pid))
	if err := os.MkdirAll(t.Dir, 0o700); err == nil {
		_ = os.WriteFile(path, []byte(startTime(cmd.Process.Pid)), 0o600)
	}
	return func() { _ = os.Remove(path) }
}

// KillLeftovers 终止上次遗留的进程组，返回终止的数量。
func (t Tracker) KillLeftovers() int {
	entries, _ := os.ReadDir(t.Dir)
	killed := 0
	for _, e := range entries {
		path := filepath.Join(t.Dir, e.Name())
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 1 {
			continue
		}
		want, err := os.ReadFile(path)
		// 比较启动时间，避免进程号被重复使用时误伤其他程序
		if err == nil && len(want) > 0 && startTime(pid) == string(want) && syscall.Kill(-pid, syscall.SIGKILL) == nil {
			killed++
		}
		_ = os.Remove(path)
	}
	return killed
}

func startTime(pid int) string {
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
