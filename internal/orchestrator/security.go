package orchestrator

import (
	"agentforge/internal/provider"
	"agentforge/internal/store"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// planRecord is a versioned, canonical representation of the immutable execution
// plan. Keep the field list and order explicit: approvals must not depend on Go's
// default struct encoding or a map's iteration order.
type planRecord struct {
	Version           int                 `json:"version"`
	ID                string              `json:"id"`
	Project           string              `json:"project"`
	Task              string              `json:"task"`
	Provider          string              `json:"provider"`
	Role              string              `json:"role"`
	Prompt            string              `json:"prompt"`
	Check             string              `json:"check"`
	Base              string              `json:"base"`
	Branch            string              `json:"branch"`
	Worktree          string              `json:"worktree"`
	Timeout           int                 `json:"timeout"`
	Sandbox           string              `json:"sandbox"`
	ProviderSpec      provider.Descriptor `json:"provider_spec"`
	MeteredApproved   bool                `json:"metered_approved"`
	InstructionDigest string              `json:"instruction_digest"`
}

func policy(r Run) string {
	b, _ := json.Marshal(planRecord{
		Version: 3, ID: r.ID, Project: r.Project, Task: r.Task,
		Provider: r.Provider, Role: r.Role, Prompt: r.Prompt, Check: r.Check,
		Base: r.Base, Branch: r.Branch, Worktree: r.Worktree,
		Timeout: r.Timeout, Sandbox: r.Sandbox, ProviderSpec: r.ProviderSpec, MeteredApproved: r.MeteredApproved,
		InstructionDigest: r.InstructionDigest,
	})
	return digest(b)
}

// RevisionFingerprint identifies the current user-visible run record revision.
// It deliberately excludes Updated, which changes on every persistence operation.
func RevisionFingerprint(r Run) string {
	canonical := struct {
		Version           int                 `json:"version"`
		ID                string              `json:"id"`
		Project           string              `json:"project"`
		Task              string              `json:"task"`
		Provider          string              `json:"provider"`
		Role              string              `json:"role"`
		Prompt            string              `json:"prompt"`
		Check             string              `json:"check"`
		Base              string              `json:"base"`
		Branch            string              `json:"branch"`
		Worktree          string              `json:"worktree"`
		Status            string              `json:"status"`
		Candidate         string              `json:"candidate"`
		Verified          string              `json:"verified"`
		Error             string              `json:"error"`
		Sandbox           string              `json:"sandbox"`
		Policy            string              `json:"policy"`
		ApprovedRevision  string              `json:"approved_revision"`
		Timeout           int                 `json:"timeout"`
		ProviderSpec      provider.Descriptor `json:"provider_spec"`
		MeteredApproved   bool                `json:"metered_approved"`
		InstructionDigest string              `json:"instruction_digest"`
	}{
		Version: 3, ID: r.ID, Project: r.Project, Task: r.Task,
		Provider: r.Provider, Role: r.Role, Prompt: r.Prompt, Check: r.Check,
		Base: r.Base, Branch: r.Branch, Worktree: r.Worktree, Status: r.Status,
		Candidate: r.Candidate, Verified: r.Verified, Error: r.Error,
		Sandbox: r.Sandbox, Policy: r.Policy, ApprovedRevision: r.ApprovedRevision,
		Timeout: r.Timeout, ProviderSpec: r.ProviderSpec, MeteredApproved: r.MeteredApproved,
		InstructionDigest: r.InstructionDigest,
	}
	b, _ := json.Marshal(canonical)
	return digest(b)
}
func terminal(s string) bool { return s == "merged" || s == "failed" || s == "abandoned" }
func reserve(root, p, task string) error {
	entries, e := os.ReadDir(root)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !idPattern.MatchString(entry.Name()) {
			continue
		}
		r, e := load(filepath.Join(root, entry.Name()))
		if e != nil {
			return e
		}
		if r.Project == p && r.Task == task && !terminal(r.Status) {
			return fmt.Errorf("task reserved by %s", r.ID)
		}
	}
	return nil
}
func seal(d string, r Run) error {
	b, e := os.ReadFile(filepath.Join(d, "verify.log"))
	if e != nil {
		return e
	}
	return store.Write(filepath.Join(d, "evidence.sha256"), []byte(digest([]byte(policy(r)+r.Candidate+digest(b)))))
}
func evidence(d string, r Run) error {
	b, e := os.ReadFile(filepath.Join(d, "verify.log"))
	if e != nil {
		return e
	}
	s, e := os.ReadFile(filepath.Join(d, "evidence.sha256"))
	if e != nil {
		return e
	}
	if string(s) != digest([]byte(policy(r)+r.Candidate+digest(b))) {
		return fmt.Errorf("evidence integrity mismatch")
	}
	return nil
}

var (
	secretLine        = regexp.MustCompile(`(?i)(bearer\s+\S+|(?:api[_-]?key|token|password|secret|authorization)\s*[:=]\s*[^\s]+)`)
	secretEnvironment = regexp.MustCompile(`(?i)(token|secret|password|key)`)
)

type redactedExecutionError struct {
	message string
	cause   error
}

func (e redactedExecutionError) Error() string { return e.message }
func (e redactedExecutionError) Unwrap() error { return e.cause }

func redactSensitiveText(value string) string {
	value = secretLine.ReplaceAllString(value, "[REDACTED]")
	for _, entry := range os.Environ() {
		key, secret, ok := strings.Cut(entry, "=")
		if ok && len(secret) >= 4 && secretEnvironment.MatchString(key) {
			value = strings.ReplaceAll(value, secret, "[REDACTED]")
		}
	}
	return value
}

// Bounded line buffering handles secrets split across writes. Oversized lines are discarded.
type redactor struct {
	mu      sync.Mutex
	out     *os.File
	pending []byte
	dropped bool
	written int
}

func (w *redactor) flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.flushLine()
}

func (w *redactor) flushLine() error {
	s := string(w.pending)
	if w.dropped {
		s = "[oversized line omitted]"
	}
	s = redactSensitiveText(s)
	w.pending = nil
	w.dropped = false
	if w.written >= 4<<20 {
		return nil
	}
	n, e := fmt.Fprintln(w.out, s)
	w.written += n
	return e
}
func (w *redactor) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range b {
		if c == '\n' {
			if e := w.flushLine(); e != nil {
				return 0, e
			}
		} else if len(w.pending) < 65536 {
			w.pending = append(w.pending, c)
		} else {
			w.dropped = true
		}
	}
	return len(b), nil
}
func Capabilities() {
	registry, err := provider.DefaultRegistry()
	if err != nil {
		fmt.Printf("provider registry unavailable: %v\n", err)
		return
	}
	for _, spec := range registry.Descriptors() {
		availability := "registered"
		if spec.Mode == provider.ModeCLI {
			if executable, err := registry.Executable(spec.ID); err != nil {
				availability = "unavailable"
			} else {
				availability = "present: " + executable + " (presence only)"
			}
		}
		fmt.Printf("%s mode=%s availability=%s network=%t metered=%t host_credentials=%t worktree_read=%t worktree_write=%t\n",
			spec.ID, spec.Mode, availability, spec.Capabilities.Network, spec.Capabilities.Metered,
			spec.Capabilities.HostCredentials, spec.Capabilities.WorktreeRead, spec.Capabilities.WorktreeWrite)
	}
	if docker, err := exec.LookPath("docker"); err != nil {
		fmt.Println("docker unavailable")
	} else {
		fmt.Printf("docker %s (presence only)\n", docker)
	}
}
func Prune(root string, days int) error {
	if days < 1 {
		return fmt.Errorf("days must be positive")
	}
	entries, e := os.ReadDir(root)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !idPattern.MatchString(entry.Name()) {
			continue
		}
		d := filepath.Join(root, entry.Name())
		u, e := store.Lock(filepath.Join(d, "run.lock"))
		if e != nil {
			return e
		}
		r, e := load(d)
		if e == nil && terminal(r.Status) && time.Since(r.Updated) > time.Duration(days)*24*time.Hour {
			for _, n := range []string{"agent.log", "verify.log"} {
				if x := os.Remove(filepath.Join(d, n)); x != nil && !os.IsNotExist(x) {
					e = x
					break
				}
			}
		}
		u()
		if e != nil {
			return e
		}
	}
	return nil
}

// EvidenceStatus checks the existing local seal without changing run state.
func EvidenceStatus(root, id string) string {
	r, e := Show(root, id)
	if e != nil {
		return "unavailable"
	}
	if r.Verified == "" {
		return "not verified"
	}
	if r.Policy != policy(r) || r.Verified != r.Candidate || evidence(filepath.Join(root, id), r) != nil {
		return "missing or invalid"
	}
	return "local seal valid"
}
