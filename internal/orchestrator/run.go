// Package orchestrator implements explicitly approved, local, single-run execution.
package orchestrator

import (
	"agentforge/internal/guardrails"
	"agentforge/internal/process"
	providerplugin "agentforge/internal/provider"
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
	Sandbox                                                                                                      string
	Policy                                                                                                       string
	ApprovedRevision                                                                                             string
	Timeout                                                                                                      int
	Updated                                                                                                      time.Time
	ProviderSpec                                                                                                 providerplugin.Descriptor `json:"provider_spec"`
	MeteredApproved                                                                                              bool                      `json:"metered_approved,omitempty"`
	InstructionDigest                                                                                            string                    `json:"instruction_digest"`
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
func Plan(root, p, task, provider, role, prompt, check string, timeout int) (Run, error) {
	return PlanSandbox(root, p, task, provider, role, prompt, check, timeout, "")
}
func PlanSandbox(root, p, task, provider, role, prompt, check string, timeout int, sandbox string) (Run, error) {
	registry, err := providerplugin.DefaultRegistry()
	if err != nil {
		return Run{}, err
	}
	return PlanSandboxWithRegistry(root, p, task, provider, role, prompt, check, timeout, sandbox, registry)
}

func PlanSandboxWithRegistry(root, p, task, providerID, role, prompt, check string, timeout int, sandbox string, registry *providerplugin.Registry) (Run, error) {
	var r Run
	if sandbox != "" && (providerID != "manual" || !regexp.MustCompile(`^[a-zA-Z0-9./:_-]+@sha256:[a-f0-9]{64}$`).MatchString(sandbox)) {
		return r, fmt.Errorf("sandbox requires manual provider and digest-pinned verification image")
	}
	if registry == nil {
		return r, fmt.Errorf("provider registry is required")
	}
	_, providerSpec, err := registry.Resolve(providerID)
	if err != nil {
		return r, err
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
	if e := clean(p); e != nil {
		return r, e
	}
	instructionDigest, e := guardrails.Fingerprint(p)
	if e != nil {
		return r, fmt.Errorf("project guardrails: %w", e)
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
	r = Run{ID: id, Project: p, Task: task, Provider: providerID, Role: role, Prompt: prompt, Check: check, Base: base, Branch: branch, Worktree: filepath.Join(d, "worktree"), Status: "planned", Timeout: timeout, ProviderSpec: providerSpec, InstructionDigest: instructionDigest}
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
	return ExecuteAtRevisionWithApproval(ctx, root, id, op, expectedRevision, expectedCandidate, ApprovalOptions{})
}

func ExecuteAtRevisionWithApproval(ctx context.Context, root, id, op, expectedRevision, expectedCandidate string, approval ApprovalOptions) error {
	registry, err := providerplugin.DefaultRegistry()
	if err != nil {
		return err
	}
	return ExecuteAtRevisionWithRegistry(ctx, root, id, op, expectedRevision, expectedCandidate, approval, registry)
}

type ApprovalOptions struct {
	AllowMetered bool
}

func ExecuteAtRevisionWithRegistry(ctx context.Context, root, id, op, expectedRevision, expectedCandidate string, approval ApprovalOptions, registry *providerplugin.Registry) error {
	if registry == nil {
		return fmt.Errorf("provider registry is required")
	}
	if approval.AllowMetered && op != "approve" {
		return fmt.Errorf("metered approval is only valid with approve")
	}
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
	if op == "approve" {
		current, fingerprintErr := guardrails.Fingerprint(r.Project)
		if fingerprintErr != nil {
			return fmt.Errorf("project guardrails: %w", fingerprintErr)
		}
		if r.InstructionDigest != "" && current != r.InstructionDigest {
			return fmt.Errorf("project instructions changed after planning; refresh and replan")
		}
		r.InstructionDigest = current
	}
	if op == "start" || op == "merge" {
		if err := verifyInstructionBinding(r.Project, r.InstructionDigest); err != nil {
			return err
		}
	}
	require := func(s string) error {
		if r.Status != s {
			return fmt.Errorf("expected %s, got %s", s, r.Status)
		}
		return nil
	}
	fail := func(e error) error {
		r.Status = "failed"
		safeErr := redactedExecutionError{message: redactSensitiveText(e.Error()), cause: e}
		r.Error = safeErr.Error()
		if se := r.save(d); se != nil {
			return fmt.Errorf("%v; save: %w", safeErr, se)
		}
		return safeErr
	}
	if r.Policy != "" && r.Policy != policy(r) && !(op == "approve" && r.Status == "planned") {
		return fmt.Errorf("approved policy changed")
	}
	switch op {
	case "approve":
		if e = require("planned"); e != nil {
			return e
		}
		_, spec, resolveErr := registry.Resolve(r.Provider)
		if resolveErr != nil {
			return resolveErr
		}
		if r.ProviderSpec.ID != "" && r.ProviderSpec != spec {
			return fmt.Errorf("provider contract changed; replan and review again")
		}
		if spec.Capabilities.Metered && !approval.AllowMetered {
			return fmt.Errorf("provider may incur metered charges; explicit --allow-metered approval required")
		}
		if approval.AllowMetered && !spec.Capabilities.Metered {
			return fmt.Errorf("provider does not require metered approval")
		}
		r.ProviderSpec = spec
		r.MeteredApproved = approval.AllowMetered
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
		plugin, spec, resolveErr := registry.Resolve(r.Provider)
		if resolveErr != nil {
			return resolveErr
		}
		if r.ProviderSpec != spec {
			return fmt.Errorf("provider contract changed; replan and approve again")
		}
		if spec.Capabilities.Metered && !r.MeteredApproved {
			return fmt.Errorf("metered provider lacks explicit charge approval")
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
		if spec.Mode == providerplugin.ModeManual {
			r.Status = "manual"
			return r.save(d)
		}
		r.Status = "running"
		if e = r.save(d); e != nil {
			return e
		}
		request := providerplugin.Request{RunID: r.ID, Role: r.Role, Prompt: r.Prompt, Worktree: r.Worktree}
		if e = runSupervised(ctx, d, "agent.log", r.Timeout, func(pluginCtx context.Context, output io.Writer) error {
			return plugin.Execute(pluginCtx, request, output)
		}); e != nil {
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
		if e = verifyInstructionBinding(r.Worktree, r.InstructionDigest); e != nil {
			return fmt.Errorf("candidate changed project instructions: %w", e)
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
		if e = verifyInstructionBinding(r.Worktree, r.InstructionDigest); e != nil {
			return fmt.Errorf("candidate changed project instructions: %w", e)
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
		if e = verifyInstructionBinding(r.Worktree, r.InstructionDigest); e != nil {
			return fail(fmt.Errorf("verification changed project instructions: %w", e))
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
	return runSupervised(parent, d, logname, seconds, func(ctx context.Context, output io.Writer) error {
		c := process.Command(ctx, name, args...)
		c.Dir = p
		c.Stdout = output
		c.Stderr = output
		c.Stdin = nil
		return c.Run()
	})
}

func verifyInstructionBinding(project, expected string) error {
	if expected == "" {
		return fmt.Errorf("run has no approved project instruction fingerprint; abandon and replan")
	}
	current, err := guardrails.Fingerprint(project)
	if err != nil {
		return fmt.Errorf("project guardrails: %w", err)
	}
	if current != expected {
		return fmt.Errorf("project instructions changed after approval; refresh and replan")
	}
	return nil
}

func runSupervised(parent context.Context, d, logname string, seconds int, execute func(context.Context, io.Writer) error) error {
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	f, e := os.OpenFile(filepath.Join(d, logname), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	w := &redactor{out: f}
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
	e = execute(ctx, w)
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
