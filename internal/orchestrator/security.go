package orchestrator

import (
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
	"time"
)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func policy(r Run) string {
	b, _ := json.Marshal([]any{r.ID, r.Project, r.Task, r.Provider, r.Role, r.Prompt, r.Check, r.Base, r.Branch, r.Worktree, r.Timeout, r.Sandbox})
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

var secretLine = regexp.MustCompile(`(?i)(bearer\s+\S+|(?:api[_-]?key|token|password|secret|authorization)\s*[:=]\s*[^\s]+)`)

// Bounded line buffering handles secrets split across writes. Oversized lines are discarded.
type redactor struct {
	out     *os.File
	pending []byte
	dropped bool
	written int
}

func (w *redactor) flush() error {
	s := string(w.pending)
	if w.dropped {
		s = "[oversized line omitted]"
	}
	s = secretLine.ReplaceAllString(s, "[REDACTED]")
	for _, v := range os.Environ() {
		k, val, ok := strings.Cut(v, "=")
		if ok && len(val) >= 4 && regexp.MustCompile(`(?i)(token|secret|password|key)`).MatchString(k) {
			s = strings.ReplaceAll(s, val, "[REDACTED]")
		}
	}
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
	for _, c := range b {
		if c == '\n' {
			if e := w.flush(); e != nil {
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
	for _, n := range []string{"codex", "claude", "gemini", "docker"} {
		p, e := exec.LookPath(n)
		if e != nil {
			fmt.Printf("%s unavailable\n", n)
		} else {
			fmt.Printf("%s %s (presence only)\n", n, p)
		}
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
