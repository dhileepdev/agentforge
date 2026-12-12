package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lock")
	release, e := Lock(p)
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		r, e := Lock(p)
		if e == nil {
			r()
		}
		done <- e
	}()
	select {
	case <-done:
		t.Fatal("lock not exclusive")
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
func TestCrashRecovery(t *testing.T) {
	if p := os.Getenv("AF_TEST_LOCK"); p != "" {
		_, e := Lock(p)
		if e != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	p := filepath.Join(t.TempDir(), "lock")
	c := exec.Command(os.Args[0], "-test.run=^TestCrashRecovery$")
	c.Env = append(os.Environ(), "AF_TEST_LOCK="+p)
	if e := c.Run(); e != nil {
		t.Fatal(e)
	}
	r, e := Lock(p)
	if e != nil {
		t.Fatal(e)
	}
	r()
}
