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

func TestEvidenceTamper(t *testing.T) {
	d := t.TempDir()
	r := Run{Candidate: "abc", Check: "test"}
	p := filepath.Join(d, "verify.log")
	os.WriteFile(p, []byte("pass"), 0600)
	if e := seal(d, r); e != nil {
		t.Fatal(e)
	}
	if e := evidence(d, r); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(p, []byte("changed"), 0600)
	if evidence(d, r) == nil {
		t.Fatal("tamper accepted")
	}
}
func TestRedaction(t *testing.T) {
	f, e := os.CreateTemp(t.TempDir(), "log")
	if e != nil {
		t.Fatal(e)
	}
	w := &redactor{out: f}
	w.Write([]byte("token=abc"))
	w.Write([]byte("def\n"))
	f.Close()
	b, _ := os.ReadFile(f.Name())
	if string(b) != "[REDACTED]\n" {
		t.Fatalf("unexpected %q", b)
	}
}
func TestReservation(t *testing.T) {
	d := t.TempDir()
	id := "123456789012345678901234"
	p := filepath.Join(d, id)
	os.Mkdir(p, 0700)
	r := Run{Project: "p", Task: "A", Status: "planned"}
	if e := r.save(p); e != nil {
		t.Fatal(e)
	}
	if reserve(d, "p", "A") == nil {
		t.Fatal("duplicate accepted")
	}
	r.Status = "abandoned"
	r.save(p)
	if e := reserve(d, "p", "A"); e != nil {
		t.Fatal(e)
	}
}
