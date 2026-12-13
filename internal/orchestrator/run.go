// Package orchestrator implements explicitly approved, local, single-run execution.
package orchestrator

import (
	"agentforge/internal/process"
	"agentforge/internal/store"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Run struct {
	ID, Project, Task, Provider, Role, Prompt, Check, Base, Branch, Worktree, Status, Candidate, Verified, Error string
	Sandbox                                                                                                      string
	Policy                                                                                                       string
	ApprovedRevision                                                                                             string
	Timeout                                                                                                      int
	Updated                                                                                                      time.Time
}

var idPattern = regexp.MustCompile(`^[a-f0-9]{24}$`)

func git(p string, a ...string) (string, error) {
	b, e := exec.Command("git", append([]string{"-C", p}, a...)...).CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("git: %s: %w", b, e)
	}
	return strings.TrimSpace(string(b)), nil
}
func clean(p string) error {
	s, e := git(p, "status", "--porcelain", "--untracked-files=all")
	if e != nil {
		return e
	}
	if s != "" {
		return fmt.Errorf("worktree must be clean: %s", p)
	}
	return nil
}
func (r *Run) save(d string) error {
	r.Updated = time.Now().UTC()
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	return store.Write(filepath.Join(d, "run.json"), b)
}
func load(d string) (Run, error) {
	var r Run
	b, e := os.ReadFile(filepath.Join(d, "run.json"))
	if e == nil {
		e = json.Unmarshal(b, &r)
	}
	return r, e
}
func adapter(provider, prompt string) (string, []string, error) {
	switch provider {
	case "codex":
		return "codex", []string{"exec", "--sandbox", "workspace-write", "--", prompt}, nil
	case "claude":
		return "claude", []string{"-p", "--permission-mode", "default", "--", prompt}, nil
	case "gemini":
		return "gemini", []string{"--approval-mode", "default", "-p", prompt}, nil
	case "manual":
		return "", nil, nil
	}
	return "", nil, fmt.Errorf("unknown provider")
}
func Plan(root, p, task, provider, role, prompt, check string, timeout int) (Run, error) {
	return PlanSandbox(root, p, task, provider, role, prompt, check, timeout, "")
}
func PlanSandbox(root, p, task, provider, role, prompt, check string, timeout int, sandbox string) (Run, error) {
	var r Run
	if sandbox != "" && (provider != "manual" || !regexp.MustCompile(`^[a-zA-Z0-9./:_-]+@sha256:[a-f0-9]{64}$`).MatchString(sandbox)) {
		return r, fmt.Errorf("sandbox requires manual provider and digest-pinned verification image")
	}
	var e error
	p, e = filepath.EvalSymlinks(p)
	if e != nil {
		return r, e
	}
	p, e = filepath.Abs(p)
	if e != nil {
		return r, e
	}
	unlock, e := store.Lock(filepath.Join(root, "reservations.lock"))
	if e != nil {
		return r, e
	}
	defer unlock()
	if e = reserve(root, p, task); e != nil {
		return r, e
	}
	if task == "" || prompt == "" || check == "" || timeout < 1 || timeout > 3600 {
		return r, fmt.Errorf("task, prompt, check and timeout 1..3600 required")
	}
	if _, _, e := adapter(provider, prompt); e != nil {
		return r, e
	}
	if e := clean(p); e != nil {
		return r, e
	}
	base, e := git(p, "rev-parse", "HEAD")
	if e != nil {
		return r, e
	}
	branch, e := git(p, "symbolic-ref", "--short", "HEAD")
	if e != nil {
		return r, e
	}
	var b [12]byte
	if _, e = rand.Read(b[:]); e != nil {
		return r, e
	}
	id := hex.EncodeToString(b[:])
	d := filepath.Join(root, id)
	if e = os.MkdirAll(d, 0700); e != nil {
		return r, e
	}
	r = Run{ID: id, Project: p, Task: task, Provider: provider, Role: role, Prompt: prompt, Check: check, Base: base, Branch: branch, Worktree: filepath.Join(d, "worktree"), Status: "planned", Timeout: timeout}
	r.Sandbox = sandbox
	r.Policy = policy(r)
	return r, r.save(d)
}
func Show(root, id string) (Run, error) {
	if !idPattern.MatchString(id) {
		return Run{}, fmt.Errorf("invalid run ID")
	}
	return load(filepath.Join(root, id))
}
func Execute(ctx context.Context, root, id, op string) error {
	return ExecuteAtRevision(ctx, root, id, op, "", "")
}

// ExecuteAtRevision applies an operation only to the run revision the caller reviewed.
// expectedCandidate separately binds merge approval to the exact submitted commit.
func ExecuteAtRevision(ctx context.Context, root, id, op, expectedRevision, expectedCandidate string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid run ID")
	}
	d := filepath.Join(root, id)
	if _, e := os.Stat(filepath.Join(d, "run.json")); e != nil {
		return e
	}
	if op == "cancel" {
		r, e := load(d)
		if e != nil {
			return e
		}
		if r.Status != "running" && r.Status != "verifying" {
			return fmt.Errorf("no active process")
		}
		return store.Write(filepath.Join(d, "cancel"), []byte("cancel"))
	}
	unlock, e := store.Lock(filepath.Join(d, "run.lock"))
	if e != nil {
		return e
	}
	defer unlock()
	r, e := load(d)
	if e != nil {
		return e
	}
	if r.ID != id || r.Worktree != filepath.Join(d, "worktree") {
		return fmt.Errorf("invalid run record")
	}
	if expectedRevision != "" && expectedRevision != RevisionFingerprint(r) {
		return fmt.Errorf("stale run revision; refresh and review again")
	}
	if expectedCandidate != "" && expectedCandidate != r.Candidate {
		return fmt.Errorf("candidate commit changed; review again")
	}
	require := func(s string) error {
		if r.Status != s {
			return fmt.Errorf("expected %s, got %s", s, r.Status)
		}
		return nil
	}
	fail := func(e error) error {
		r.Status = "failed"
		r.Error = e.Error()
		if se := r.save(d); se != nil {
			return fmt.Errorf("%v; save: %w", e, se)
		}
		return e
	}
	if r.Policy != "" && r.Policy != policy(r) && !(op == "approve" && r.Status == "planned") {
		return fmt.Errorf("approved policy changed")
	}
	switch op {
	case "approve":
		if e = require("planned"); e != nil {
			return e
		}
		r.Policy = policy(r)
		r.ApprovedRevision = r.Policy
		r.Status = "approved"
		return r.save(d)
	case "start":
		if e = require("approved"); e != nil {
			return e
		}
		if r.Policy == "" || r.ApprovedRevision == "" {
			return fmt.Errorf("legacy approval lacks policy fingerprint; abandon and replan")
		}
		if r.ApprovedRevision != policy(r) {
			return fmt.Errorf("execution approval is stale; replan and approve again")
		}
		if e = clean(r.Project); e != nil {
			return e
		}
		head, e := git(r.Project, "rev-parse", "HEAD")
		if e != nil || head != r.Base {
			return fmt.Errorf("base changed; replan")
		}
		r.Status = "preparing"
		if e = r.save(d); e != nil {
			return e
		}
		if _, e = git(r.Project, "worktree", "add", "-b", "agentforge/"+id, r.Worktree, r.Base); e != nil {
			return fail(e)
		}
		if r.Provider == "manual" {
			r.Status = "manual"
			return r.save(d)
		}
		name, args, e := adapter(r.Provider, r.Prompt)
		if e != nil {
			return fail(e)
		}
		r.Status = "running"
		if e = r.save(d); e != nil {
			return e
		}
		if e = runCommand(ctx, d, r.Worktree, "agent.log", r.Timeout, name, args...); e != nil {
			return fail(e)
		}
		r.Status = "review"
		return r.save(d)
	case "submit":
		if r.Status != "manual" && r.Status != "review" {
			return fmt.Errorf("run not ready for submission")
		}
		if e = clean(r.Worktree); e != nil {
			return e
		}
		r.Candidate, e = git(r.Worktree, "rev-parse", "HEAD")
		if e != nil {
			return e
		}
		if r.Candidate == r.Base {
			return fmt.Errorf("no committed changes")
		}
		if _, e = git(r.Worktree, "merge-base", "--is-ancestor", r.Base, r.Candidate); e != nil {
			return e
		}
		r.Status = "submitted"
		return r.save(d)
	case "verify":
		if e = require("submitted"); e != nil {
			return e
		}
		if e = clean(r.Worktree); e != nil {
			return e
		}
		head, e := git(r.Worktree, "rev-parse", "HEAD")
		if e != nil || head != r.Candidate {
			return fmt.Errorf("candidate changed")
		}
		r.Status = "verifying"
		if e = r.save(d); e != nil {
			return e
		}
		name, args := "bash", []string{"-c", r.Check}
		if r.Sandbox != "" {
			name = "docker"
			args = []string{"run", "--rm", "--name", "af-" + id, "--pull=never", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=128", "--memory=1g", "--cpus=2", "--user=65534:65534", "--tmpfs", "/tmp:rw,nosuid,nodev,size=128m", "--mount", "type=bind,src=" + r.Worktree + ",dst=/workspace,readonly", "-w", "/workspace", r.Sandbox, "bash", "-c", r.Check}
		}
		if r.Sandbox != "" {
			defer exec.Command("docker", "rm", "-f", "af-"+id).Run()
		}
		if e = runCommand(ctx, d, r.Worktree, "verify.log", r.Timeout, name, args...); e != nil {
			return fail(e)
		}
		head, e = git(r.Worktree, "rev-parse", "HEAD")
		if e != nil || head != r.Candidate {
			return fail(fmt.Errorf("candidate changed during verification"))
		}
		if e = clean(r.Worktree); e != nil {
			return fail(e)
		}
		if e = seal(d, r); e != nil {
			return fail(e)
		}
		r.Verified = head
		r.Status = "verified"
		return r.save(d)
	case "review":
		if r.Candidate == "" {
			return fmt.Errorf("submit candidate first")
		}
		out, e := git(r.Project, "diff", r.Base, r.Candidate)
		fmt.Println(out)
		return e
	case "merge":
		if e = require("verified"); e != nil {
			return e
		}
		if e = evidence(d, r); e != nil {
			return e
		}
		if r.Verified != r.Candidate {
			return fmt.Errorf("verification mismatch")
		}
		if expectedCandidate != "" && expectedCandidate != r.Verified {
			return fmt.Errorf("verified candidate changed; review again")
		}
		if _, e = git(r.Project, "cat-file", "-e", r.Candidate+"^{commit}"); e != nil {
			return fmt.Errorf("candidate commit unavailable: %w", e)
		}
		if _, e = git(r.Project, "merge-base", "--is-ancestor", r.Base, r.Candidate); e != nil {
			return fmt.Errorf("candidate is not based on approved base")
		}
		lock, e := store.Lock(filepath.Join(root, "merge.lock"))
		if e != nil {
			return e
		}
		defer lock()
		if e = clean(r.Project); e != nil {
			return e
		}
		head, e := git(r.Project, "rev-parse", "HEAD")
		if e != nil || head != r.Base {
			return fmt.Errorf("base changed; replan")
		}
		branch, e := git(r.Project, "symbolic-ref", "--short", "HEAD")
		if e != nil || branch != r.Branch {
			return fmt.Errorf("target branch changed")
		}
		r.Status = "merging"
		if e = r.save(d); e != nil {
			return e
		}
		if _, e = git(r.Project, "merge", "--ff-only", r.Candidate); e != nil {
			return fail(e)
		}
		head, e = git(r.Project, "rev-parse", "HEAD")
		if e != nil || head != r.Candidate {
			return fmt.Errorf("target changed during merge; run recover and inspect")
		}
		branch, e = git(r.Project, "symbolic-ref", "--short", "HEAD")
		if e != nil || branch != r.Branch {
			return fmt.Errorf("target branch changed during merge; run recover and inspect")
		}
		if e = clean(r.Project); e != nil {
			return fmt.Errorf("target worktree changed during merge; run recover and inspect: %w", e)
		}
		r.Status = "merged"
		return r.save(d)
	case "recover":
		if r.Status != "running" && r.Status != "verifying" && r.Status != "preparing" && r.Status != "merging" {
			return fmt.Errorf("not interrupted")
		}
		if r.Status == "merging" {
			head, x := git(r.Project, "rev-parse", "HEAD")
			branch, y := git(r.Project, "symbolic-ref", "--short", "HEAD")
			if x == nil && y == nil && branch == r.Branch && head == r.Candidate && clean(r.Project) == nil && evidence(d, r) == nil {
				r.Status = "merged"
				return r.save(d)
			}
		}
		if r.Sandbox != "" {
			if e := exec.Command("docker", "rm", "-f", "af-"+id).Run(); e != nil {
				return fmt.Errorf("inspect sandbox before recovery: %w", e)
			}
		}
		return fail(fmt.Errorf("interrupted; inspect worktree and target manually; no automatic retry"))
	case "abandon":
		if terminal(r.Status) || r.Status == "merging" || r.Status == "running" || r.Status == "verifying" || r.Status == "preparing" {
			return fmt.Errorf("cannot abandon in %s", r.Status)
		}
		r.Status = "abandoned"
		return r.save(d)
	case "cleanup":
		if r.Status != "merged" {
			return fmt.Errorf("cleanup only for merged runs")
		}
		if _, e = os.Stat(r.Worktree); os.IsNotExist(e) {
			return nil
		}
		if e = clean(r.Worktree); e != nil {
			return e
		}
		head, e := git(r.Worktree, "rev-parse", "HEAD")
		if e != nil || head != r.Candidate {
			return fmt.Errorf("worktree changed")
		}
		_, e = git(r.Project, "worktree", "remove", r.Worktree)
		return e
	}
	return fmt.Errorf("unknown run operation")
}
func runCommand(parent context.Context, d, p, logname string, seconds int, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	f, e := os.OpenFile(filepath.Join(d, logname), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	c := process.Command(ctx, name, args...)
	c.Dir = p
	w := &redactor{out: f}
	c.Stdout = w
	c.Stderr = w
	done := make(chan struct{})
	defer close(done)
	go func() {
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, e := os.Stat(filepath.Join(d, "cancel")); e == nil {
					cancel()
					return
				}
			}
		}
	}()
	e = c.Run()
	if se := w.flush(); se != nil {
		return se
	}
	if se := f.Sync(); se != nil {
		return se
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return e
}
