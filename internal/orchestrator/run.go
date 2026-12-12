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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Run struct {
	ID, Project, Task, Provider, Role, Prompt, Check, Base, Branch, Worktree, Status, Candidate, Verified, Error string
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
	var r Run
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
	return r, r.save(d)
}
func Show(root, id string) (Run, error) {
	if !idPattern.MatchString(id) {
		return Run{}, fmt.Errorf("invalid run ID")
	}
	return load(filepath.Join(root, id))
}
func Execute(ctx context.Context, root, id, op string) error {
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
	switch op {
	case "approve":
		if e = require("planned"); e != nil {
			return e
		}
		r.Status = "approved"
		return r.save(d)
	case "start":
		if e = require("approved"); e != nil {
			return e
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
		if e = runCommand(ctx, d, r.Worktree, "verify.log", r.Timeout, "bash", "-c", r.Check); e != nil {
			return fail(e)
		}
		head, e = git(r.Worktree, "rev-parse", "HEAD")
		if e != nil || head != r.Candidate {
			return fail(fmt.Errorf("candidate changed during verification"))
		}
		if e = clean(r.Worktree); e != nil {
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
		if r.Verified != r.Candidate {
			return fmt.Errorf("verification mismatch")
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
		r.Status = "merged"
		return r.save(d)
	case "recover":
		if r.Status != "running" && r.Status != "verifying" && r.Status != "preparing" && r.Status != "merging" {
			return fmt.Errorf("not interrupted")
		}
		return fail(fmt.Errorf("interrupted; inspect worktree and target manually; no automatic retry"))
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
	c.Stdout = io.MultiWriter(os.Stdout, f)
	c.Stderr = io.MultiWriter(os.Stderr, f)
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
	if se := f.Sync(); se != nil {
		return se
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return e
}
