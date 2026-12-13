package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestRevisionFingerprintBindsRecordRevision(t *testing.T) {
	r := Run{ID: "123456789012345678901234", Project: "/project", Task: "A", Prompt: "first", Status: "planned", Candidate: "a"}
	first := RevisionFingerprint(r)
	if first != RevisionFingerprint(r) {
		t.Fatal("canonical fingerprint is not stable")
	}
	r.Prompt = "changed"
	if first == RevisionFingerprint(r) {
		t.Fatal("prompt change did not change revision")
	}
	r.Prompt = "first"
	r.Candidate = "b"
	if first == RevisionFingerprint(r) {
		t.Fatal("candidate change did not change revision")
	}
	r.Candidate = "a"
	r.Status = "approved"
	if first == RevisionFingerprint(r) {
		t.Fatal("status change did not change revision")
	}
}

func TestExecutionApprovalRejectsStaleRevisionAndPlan(t *testing.T) {
	root := t.TempDir()
	id := "123456789012345678901234"
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	r := Run{ID: id, Project: "/project", Task: "A", Prompt: "approved prompt", Check: "true", Base: "base", Branch: "main", Worktree: filepath.Join(dir, "worktree"), Status: "planned", Timeout: 30}
	r.Policy = policy(r)
	if err := r.save(dir); err != nil {
		t.Fatal(err)
	}
	stale := strings.Repeat("0", 64)
	if err := ExecuteAtRevision(context.Background(), root, id, "approve", stale, ""); err == nil || !strings.Contains(err.Error(), "stale run revision") {
		t.Fatalf("stale execution approval accepted: %v", err)
	}
	r, err := Show(root, id)
	if err != nil || r.Status != "planned" {
		t.Fatalf("stale approval changed run: status=%q err=%v", r.Status, err)
	}
	if err = ExecuteAtRevision(context.Background(), root, id, "approve", RevisionFingerprint(r), ""); err != nil {
		t.Fatal(err)
	}
	r, err = Show(root, id)
	if err != nil || r.Status != "approved" || r.ApprovedRevision != policy(r) {
		t.Fatalf("approval was not bound to plan: status=%q err=%v", r.Status, err)
	}
	approvedRevision := RevisionFingerprint(r)
	r.Prompt = "different prompt"
	if err = r.save(dir); err != nil {
		t.Fatal(err)
	}
	if err = ExecuteAtRevision(context.Background(), root, id, "start", approvedRevision, ""); err == nil || !strings.Contains(err.Error(), "stale run revision") {
		t.Fatalf("stale start accepted: %v", err)
	}
	if err = Execute(context.Background(), root, id, "start"); err == nil || !strings.Contains(err.Error(), "approved policy changed") {
		t.Fatalf("edited approved plan accepted: %v", err)
	}
}

func TestConcurrentApprovalAcceptsOnlyReviewedRevisionOnce(t *testing.T) {
	root := t.TempDir()
	id := "fedcfedcfedcfedcfedcfedc"
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	r := Run{ID: id, Project: "/project", Task: "A", Prompt: "plan", Check: "true", Base: "base", Branch: "main", Worktree: filepath.Join(dir, "worktree"), Status: "planned", Timeout: 30}
	r.Policy = policy(r)
	if err := r.save(dir); err != nil {
		t.Fatal(err)
	}
	revision := RevisionFingerprint(r)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- ExecuteAtRevision(context.Background(), root, id, "approve", revision, "")
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	accepted, stale := 0, 0
	for err := range results {
		if err == nil {
			accepted++
		} else if strings.Contains(err.Error(), "stale run revision") {
			stale++
		} else {
			t.Fatalf("unexpected concurrent approval error: %v", err)
		}
	}
	if accepted != 1 || stale != 1 {
		t.Fatalf("accepted=%d stale=%d; want one each", accepted, stale)
	}
}

func TestMergeApprovalBindsCandidateCommit(t *testing.T) {
	root := t.TempDir()
	id := "abcdefabcdefabcdefabcdef"
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	r := Run{ID: id, Project: "/project", Task: "A", Prompt: "plan", Check: "true", Base: strings.Repeat("1", 40), Branch: "main", Worktree: filepath.Join(dir, "worktree"), Status: "verified", Candidate: strings.Repeat("a", 40), Verified: strings.Repeat("a", 40), Timeout: 30}
	r.Policy = policy(r)
	r.ApprovedRevision = r.Policy
	if err := r.save(dir); err != nil {
		t.Fatal(err)
	}
	approved := RevisionFingerprint(r)
	r.Candidate = strings.Repeat("b", 40)
	r.Verified = r.Candidate
	if err := r.save(dir); err != nil {
		t.Fatal(err)
	}
	if err := ExecuteAtRevision(context.Background(), root, id, "merge", approved, strings.Repeat("a", 40)); err == nil || !strings.Contains(err.Error(), "stale run revision") {
		t.Fatalf("stale merge revision accepted: %v", err)
	}
	if err := ExecuteAtRevision(context.Background(), root, id, "merge", RevisionFingerprint(r), strings.Repeat("a", 40)); err == nil || !strings.Contains(err.Error(), "candidate commit changed") {
		t.Fatalf("stale candidate approval accepted: %v", err)
	}
}
