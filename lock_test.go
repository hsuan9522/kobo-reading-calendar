package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// lockScript 取出 readingCalendar.sh 的鎖定函式，改用測試專用的鎖定資料夾。
func lockScript(t *testing.T, lockDir, body string) string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("lock test needs /proc")
	}
	source, err := os.ReadFile("readingCalendar.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(source)
	start := strings.Index(script, "isCalendarRunning() {")
	end := strings.Index(script, "if ! acquireLock; then")
	if start < 0 || end < start {
		t.Fatal("lock functions not found in readingCalendar.sh")
	}
	path := filepath.Join(t.TempDir(), "readingCalendar.sh")
	content := fmt.Sprintf("#!/bin/sh\nset -eu\nLOCK_DIR='%s'\n%s\n%s\n", lockDir, script[start:end], body)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeLock(t *testing.T, pid string) string {
	t.Helper()
	lockDir := filepath.Join(t.TempDir(), "calendar.lock")
	if err := os.Mkdir(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if pid != "" {
		if err := os.WriteFile(filepath.Join(lockDir, "pid"), []byte(pid+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return lockDir
}

func TestLockRecoversFromStaleLock(t *testing.T) {
	tests := map[string]string{
		"dead process":            "99999999",
		"missing pid file":        "",
		"pid reused by other app": fmt.Sprint(os.Getpid()),
	}
	for name, pid := range tests {
		t.Run(name, func(t *testing.T) {
			lockDir := writeLock(t, pid)
			script := lockScript(t, lockDir, "acquireLock || exit 1\n[ \"$(cat \"$LOCK_DIR/pid\")\" = \"$$\" ] || exit 3\nreleaseLock")
			if out, err := exec.Command("sh", script).CombinedOutput(); err != nil {
				t.Fatalf("start with stale lock: %v\n%s", err, out)
			}
			if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
				t.Fatalf("lock was not released: %v", err)
			}
		})
	}
}

func TestLockBlocksSecondInstance(t *testing.T) {
	lockDir := filepath.Join(t.TempDir(), "calendar.lock")
	first := exec.Command("sh", lockScript(t, lockDir, "acquireLock || exit 1\nread -r _ || true\nreleaseLock"))
	stdin, err := first.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stdin.Close()
		first.Wait()
	}()
	pidPath := filepath.Join(lockDir, "pid")
	want := fmt.Sprint(first.Process.Pid)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if got, _ := os.ReadFile(pidPath); strings.TrimSpace(string(got)) == want {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first instance did not acquire the lock")
		}
	}

	second := exec.Command("sh", lockScript(t, lockDir, "acquireLock || exit 1"))
	if err := second.Run(); err == nil {
		t.Fatal("second instance acquired a lock that is in use")
	}
	if got, _ := os.ReadFile(pidPath); strings.TrimSpace(string(got)) != want {
		t.Fatalf("lock owner changed to %q", got)
	}
}
