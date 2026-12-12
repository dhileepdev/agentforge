package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLifecycle(t *testing.T) {
	p := t.TempDir()
	if b, e := exec.Command("git", "init", p).CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	os.Mkdir(filepath.Join(p, ".project"), 0700)
	file := filepath.Join(p, "source")
	os.WriteFile(file, []byte("a"), 0600)
	run := func(op, id, title, deps, check string) error { return Run(p, "task", op, id, title, deps, check) }
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(run("add", "A", "first", "", "true"))
	must(run("add", "B", "second", "A", "false"))
	if run("verify", "B", "", "", "") == nil {
		t.Fatal("dependency bypass")
	}
	must(run("verify", "A", "", "", ""))
	if run("verify", "B", "", "", "") == nil {
		t.Fatal("failed check accepted")
	}
	s, e := load(filepath.Join(p, ".project/tasks.json"))
	must(e)
	if s.Tasks["B"].Status == "verified" {
		t.Fatal("false verified")
	}
	os.WriteFile(file, []byte("b"), 0600)
	fp, e := fingerprint(p)
	must(e)
	if verified(s, "A", fp) {
		t.Fatal("stale evidence accepted")
	}
	must(Run(p, "context", "reconcile", "", "", "", ""))
	s, e = load(filepath.Join(p, ".project/tasks.json"))
	must(e)
	if s.Tasks["A"].Status != "pending" {
		t.Fatal("not reconciled")
	}
}
func TestGraph(t *testing.T) {
	for _, d := range []string{"A", "missing"} {
		s := State{1, map[string]*Task{"A": {ID: "A", Dependencies: []string{d}}}}
		if validate(s) == nil {
			t.Fatal("invalid graph accepted")
		}
	}
}
