package orchestrator

import (
	"agentforge/internal/guardrails"
	"agentforge/internal/provider"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAdapters(t *testing.T) {
	registry, err := provider.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"codex", "claude", "gemini", "manual"} {
		if _, _, err := registry.Resolve(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := registry.Resolve("bad"); err == nil {
		t.Fatal("unknown provider accepted")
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

func TestRedactorConcurrentProviderOutput(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "provider-output")
	if err != nil {
		t.Fatal(err)
	}
	w := &redactor{out: file}
	const workers, linesPerWorker = 8, 100
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for line := 0; line < linesPerWorker; line++ {
				if _, err := w.Write([]byte("token=concurrent-secret\n")); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if err := w.flush(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Count(string(result), "[REDACTED]"), workers*linesPerWorker; got != want {
		t.Fatalf("redacted line count = %d, want %d", got, want)
	}
	if strings.Contains(string(result), "concurrent-secret") {
		t.Fatal("concurrent provider output leaked a secret")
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
	r.Status = "planned"
	r.ProviderSpec = provider.Descriptor{ID: "api", Version: "1.0.0", Mode: provider.ModeAPI, Capabilities: provider.Capabilities{Network: true, WorktreeWrite: true}}
	withProvider := RevisionFingerprint(r)
	r.ProviderSpec.Version = "1.0.1"
	if withProvider == RevisionFingerprint(r) {
		t.Fatal("provider contract change did not change revision")
	}
	r.ProviderSpec.Version = "1.0.0"
	r.MeteredApproved = true
	if withProvider == RevisionFingerprint(r) {
		t.Fatal("metered-use grant did not change revision")
	}
	r.MeteredApproved = false
	r.InstructionDigest = strings.Repeat("a", 64)
	withInstructions := RevisionFingerprint(r)
	r.InstructionDigest = strings.Repeat("b", 64)
	if withInstructions == RevisionFingerprint(r) {
		t.Fatal("instruction policy change did not change revision")
	}
}

func TestExecutionApprovalRejectsStaleRevisionAndPlan(t *testing.T) {
	root := t.TempDir()
	id := "123456789012345678901234"
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	registry, err := provider.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	_, spec, err := registry.Resolve("manual")
	if err != nil {
		t.Fatal(err)
	}
	r := Run{ID: id, Project: newGitTestRepository(t), Task: "A", Provider: "manual", ProviderSpec: spec, Prompt: "approved prompt", Check: "true", Base: "base", Branch: "main", Worktree: filepath.Join(dir, "worktree"), Status: "planned", Timeout: 30}
	r.Policy = policy(r)
	if err := r.save(dir); err != nil {
		t.Fatal(err)
	}
	stale := strings.Repeat("0", 64)
	if err := ExecuteAtRevision(context.Background(), root, id, "approve", stale, ""); err == nil || !strings.Contains(err.Error(), "stale run revision") {
		t.Fatalf("stale execution approval accepted: %v", err)
	}
	r, err = Show(root, id)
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
	registry, err := provider.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	_, spec, err := registry.Resolve("manual")
	if err != nil {
		t.Fatal(err)
	}
	r := Run{ID: id, Project: newGitTestRepository(t), Task: "A", Provider: "manual", ProviderSpec: spec, Prompt: "plan", Check: "true", Base: "base", Branch: "main", Worktree: filepath.Join(dir, "worktree"), Status: "planned", Timeout: 30}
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

func TestMeteredApprovalCannotBeGrantedToManualProvider(t *testing.T) {
	root := t.TempDir()
	id := "0123456789abcdef01234567"
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	registry, err := provider.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	_, spec, err := registry.Resolve("manual")
	if err != nil {
		t.Fatal(err)
	}
	r := Run{ID: id, Provider: "manual", ProviderSpec: spec, Project: newGitTestRepository(t), Task: "A", Prompt: "plan", Check: "true", Base: "base", Branch: "main", Worktree: filepath.Join(dir, "worktree"), Status: "planned", Timeout: 30}
	r.Policy = policy(r)
	if err := r.save(dir); err != nil {
		t.Fatal(err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, id, "approve", RevisionFingerprint(r), "", ApprovalOptions{AllowMetered: true}, registry); err == nil || !strings.Contains(err.Error(), "does not require metered approval") {
		t.Fatalf("manual provider accepted metered grant: %v", err)
	}
	current, err := Show(root, id)
	if err != nil || current.Status != "planned" || current.MeteredApproved {
		t.Fatalf("unexpected state after invalid grant: status=%q grant=%t err=%v", current.Status, current.MeteredApproved, err)
	}
}

func TestRunApprovalRejectsInstructionDrift(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	project := newGitTestRepository(t)
	registry, err := provider.NewRegistry(&supervisedTestPlugin{spec: provider.Descriptor{ID: "manual-test", Version: "1.0.0", Mode: provider.ModeManual}})
	if err != nil {
		t.Fatal(err)
	}
	planned, err := PlanSandboxWithRegistry(root, project, "TASK-POLICY", "manual-test", "backend-engineer", "approved prompt", "true", 5, "", registry)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, ".project", "CONTEXT.md")
	if err := os.WriteFile(path, []byte("changed after planning\n"), 0600); err != nil {
		t.Fatal(err)
	}
	err = ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "approve", RevisionFingerprint(planned), "", ApprovalOptions{}, registry)
	if err == nil || !strings.Contains(err.Error(), "project instructions changed after planning") {
		t.Fatalf("approval error = %v, want instruction drift rejection", err)
	}
}

func TestApprovedRunRejectsInstructionDriftBeforeStart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	project := newGitTestRepository(t)
	registry, err := provider.NewRegistry(&supervisedTestPlugin{spec: provider.Descriptor{ID: "manual-test", Version: "1.0.0", Mode: provider.ModeManual}})
	if err != nil {
		t.Fatal(err)
	}
	planned, err := PlanSandboxWithRegistry(root, project, "TASK-POLICY", "manual-test", "backend-engineer", "approved prompt", "true", 5, "", registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "approve", RevisionFingerprint(planned), "", ApprovalOptions{}, registry); err != nil {
		t.Fatal(err)
	}
	approved, err := Show(root, planned.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, ".project", "CONTEXT.md")
	if err := os.WriteFile(path, []byte("changed after approval\n"), 0600); err != nil {
		t.Fatal(err)
	}
	err = ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "start", RevisionFingerprint(approved), "", ApprovalOptions{}, registry)
	if err == nil || !strings.Contains(err.Error(), "project instructions changed after approval") {
		t.Fatalf("start error = %v, want instruction drift rejection", err)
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

type supervisedTestPlugin struct {
	spec    provider.Descriptor
	calls   int
	request provider.Request
	failure error
}

func (p *supervisedTestPlugin) Descriptor() provider.Descriptor { return p.spec }
func (p *supervisedTestPlugin) Execute(ctx context.Context, request provider.Request, output io.Writer) error {
	p.calls++
	p.request = request
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("supervisor did not set a deadline")
	}
	_, err := io.WriteString(output, "token=supervised-test-secret\n")
	if err != nil {
		return err
	}
	return p.failure
}

func TestProviderWorkflowRequiresMeteredApprovalAndRunsUnderSupervisor(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	project := newGitTestRepository(t)

	plugin := &supervisedTestPlugin{spec: provider.Descriptor{
		ID: "fake-api", Version: "1.2.3", Mode: provider.ModeAPI,
		Capabilities: provider.Capabilities{Network: true, Metered: true, HostCredentials: true, WorktreeRead: true, WorktreeWrite: true},
	}}
	registry, err := provider.NewRegistry(plugin)
	if err != nil {
		t.Fatal(err)
	}
	planned, err := PlanSandboxWithRegistry(root, project, "TASK-1", "fake-api", "backend-engineer", "approved prompt", "true", 5, "", registry)
	if err != nil {
		t.Fatal(err)
	}
	planRevision := RevisionFingerprint(planned)
	err = ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "approve", planRevision, "", ApprovalOptions{}, registry)
	if err == nil || !strings.Contains(err.Error(), "explicit --allow-metered approval required") {
		t.Fatalf("metered provider approval error = %v", err)
	}
	unchanged, err := Show(root, planned.ID)
	if err != nil || unchanged.Status != "planned" || plugin.calls != 0 {
		t.Fatalf("unapproved provider changed run: status=%q calls=%d err=%v", unchanged.Status, plugin.calls, err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "approve", planRevision, "", ApprovalOptions{AllowMetered: true}, registry); err != nil {
		t.Fatal(err)
	}
	approved, err := Show(root, planned.ID)
	if err != nil || !approved.MeteredApproved || approved.ProviderSpec != plugin.spec {
		t.Fatalf("metered grant not persisted: %+v err=%v", approved, err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "start", RevisionFingerprint(approved), "", ApprovalOptions{}, registry); err != nil {
		t.Fatal(err)
	}
	completed, err := Show(root, planned.ID)
	if err != nil || completed.Status != "review" || plugin.calls != 1 {
		t.Fatalf("supervised provider run status=%q calls=%d err=%v", completed.Status, plugin.calls, err)
	}
	if plugin.request.Prompt != "approved prompt" || plugin.request.Worktree != completed.Worktree {
		t.Fatalf("provider received unexpected request: %+v", plugin.request)
	}
	log, err := os.ReadFile(filepath.Join(root, planned.ID, "agent.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "supervised-test-secret") || !strings.Contains(string(log), "[REDACTED]") {
		t.Fatalf("provider output was not redacted: %q", log)
	}
}

func TestProviderFailureIsRecordedAndNotRetried(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	project := newGitTestRepository(t)
	failure := errors.New("provider failed token=supervised-test-secret")
	plugin := &supervisedTestPlugin{spec: provider.Descriptor{
		ID: "local-failure", Version: "1.0.0", Mode: provider.ModeLocal,
		Capabilities: provider.Capabilities{WorktreeRead: true, WorktreeWrite: true},
	}, failure: failure}
	registry, err := provider.NewRegistry(plugin)
	if err != nil {
		t.Fatal(err)
	}
	planned, err := PlanSandboxWithRegistry(root, project, "TASK-FAIL", "local-failure", "backend-engineer", "approved prompt", "true", 5, "", registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "approve", RevisionFingerprint(planned), "", ApprovalOptions{}, registry); err != nil {
		t.Fatal(err)
	}
	approved, err := Show(root, planned.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "start", RevisionFingerprint(approved), "", ApprovalOptions{}, registry)
	if !errors.Is(err, failure) {
		t.Fatalf("provider error = %v, want %v", err, failure)
	}
	if strings.Contains(err.Error(), "supervised-test-secret") || !strings.Contains(err.Error(), "[REDACTED]") {
		t.Fatalf("provider error leaked secret: %v", err)
	}
	failed, err := Show(root, planned.ID)
	if err != nil || failed.Status != "failed" || strings.Contains(failed.Error, "supervised-test-secret") || !strings.Contains(failed.Error, "[REDACTED]") {
		t.Fatalf("provider failure not journaled: status=%q error=%q err=%v", failed.Status, failed.Error, err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "start", RevisionFingerprint(failed), "", ApprovalOptions{}, registry); err == nil {
		t.Fatal("failed provider run retried automatically")
	}
	if plugin.calls != 1 {
		t.Fatalf("plugin execution count = %d, want one", plugin.calls)
	}
}

func TestSubmitRejectsCandidateInstructionChanges(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	project := newGitTestRepository(t)
	registry, err := provider.NewRegistry(&supervisedTestPlugin{spec: provider.Descriptor{ID: "manual-test", Version: "1.0.0", Mode: provider.ModeManual}})
	if err != nil {
		t.Fatal(err)
	}
	planned, err := PlanSandboxWithRegistry(root, project, "TASK-POLICY", "manual-test", "backend-engineer", "approved prompt", "true", 5, "", registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "approve", RevisionFingerprint(planned), "", ApprovalOptions{}, registry); err != nil {
		t.Fatal(err)
	}
	approved, err := Show(root, planned.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "start", RevisionFingerprint(approved), "", ApprovalOptions{}, registry); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(root, planned.ID, "worktree")
	if err := os.WriteFile(filepath.Join(worktree, ".project", "CONTEXT.md"), []byte("candidate rewrote project context\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, worktree, "add", ".project/CONTEXT.md")
	runGit(t, worktree, "commit", "-m", "change project instructions")
	manual, err := Show(root, planned.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = ExecuteAtRevisionWithRegistry(context.Background(), root, planned.ID, "submit", RevisionFingerprint(manual), "", ApprovalOptions{}, registry)
	if err == nil || !strings.Contains(err.Error(), "candidate changed project instructions") {
		t.Fatalf("submit error = %v, want candidate instruction change rejection", err)
	}
}

func newGitTestRepository(t *testing.T) string {
	t.Helper()
	project := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(project, 0755); err != nil {
		t.Fatal(err)
	}
	runGit(t, project, "init", "-b", "main")
	runGit(t, project, "config", "user.name", "AgentForge Test")
	runGit(t, project, "config", "user.email", "agentforge-test@example.invalid")
	baseline, err := guardrails.Baseline()
	if err != nil {
		t.Fatal(err)
	}
	block, err := guardrails.InstructionBlock()
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, contents []byte) {
		t.Helper()
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"AGENTS.md", ".agentforge/AGENTS.md", "CLAUDE.md", "GEMINI.md", ".cursor/rules/agentforge.mdc", ".opencode/AGENTS.md", ".opencode/skills/agentforge-guardrails/SKILL.md"} {
		write(name, append([]byte("project instructions\n\n"), block...))
	}
	write(".agentforge/PROJECT_GUARDRAILS.md", baseline)
	for _, name := range []string{".project/CONTEXT.md", ".project/STATE.md", ".project/TASKS.md", ".project/HANDOFF.md", ".project/SECURITY_REGISTER.md", "docs/IDEA.md", "docs/PRD.md", "docs/AGENT_PLAN.md", "README.md"} {
		write(name, []byte("base\n"))
	}
	for _, name := range []string{".agents/skills/agent-planner/SKILL.md", ".claude/skills/agent-planner/SKILL.md", ".cursor/skills/agent-planner/SKILL.md", ".gemini/skills/agent-planner/SKILL.md", ".opencode/skills/agent-planner/SKILL.md"} {
		write(name, []byte("agent planner skill\n"))
	}
	runGit(t, project, "add", ".")
	runGit(t, project, "commit", "-m", "baseline")
	return project
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}
}
