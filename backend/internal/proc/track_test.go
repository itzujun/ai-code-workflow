package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestKillLeftovers(t *testing.T) {
	tr := Tracker{Dir: filepath.Join(t.TempDir(), "run")}
	start := func() *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), "sleep", "30")
		KillGroupOnCancel(cmd)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	left, reused, done := start(), start(), start()
	tr.Add(left)
	tr.Add(reused)
	tr.Add(done)()
	// 进程号相同但启动时间不同，说明是别的程序，不能终止
	if err := os.WriteFile(filepath.Join(tr.Dir, strconv.Itoa(reused.Process.Pid)), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := tr.KillLeftovers(); n != 1 {
		t.Fatalf("killed %d", n)
	}
	exited := make(chan error, 1)
	go func() { exited <- left.Wait() }()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("leftover is still running")
	}
	for _, c := range []*exec.Cmd{reused, done} {
		if startTime(c.Process.Pid) == "" {
			t.Fatal("unrelated process was killed")
		}
	}
	if entries, _ := os.ReadDir(tr.Dir); len(entries) != 0 {
		t.Fatal("records were not removed")
	}
}
