package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAdapters(t *testing.T) {
	for _, p := range []string{"codex", "claude", "gemini", "manual"} {
		if _, _, e := adapter(p, "hello"); e != nil {
			t.Fatal(e)
		}
	}
	if _, _, e := adapter("bad", "x"); e == nil {
		t.Fatal("unknown accepted")
	}
}
func TestTimeout(t *testing.T) {
	d := t.TempDir()
	start := time.Now()
	if e := runCommand(context.Background(), d, d, "test.log", 1, "bash", "-c", "sleep 30 & wait"); e == nil {
		t.Fatal("timeout accepted")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("child not terminated")
	}
}
func TestCancel(t *testing.T) {
	d := t.TempDir()
	go func() {
		time.Sleep(200 * time.Millisecond)
		os.WriteFile(filepath.Join(d, "cancel"), []byte("x"), 0600)
	}()
	if e := runCommand(context.Background(), d, d, "test.log", 10, "bash", "-c", "sleep 30"); e == nil {
		t.Fatal("cancel accepted")
	}
}
func TestInvalidID(t *testing.T) {
	if _, e := Show(t.TempDir(), "../x"); e == nil {
		t.Fatal("path accepted")
	}
}
