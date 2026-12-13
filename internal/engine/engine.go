// Package engine owns structured task state; legacy Markdown is never overwritten.
package engine

import (
	"agentforge/internal/process"
	"agentforge/internal/store"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Task struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Dependencies []string `json:"dependencies"`
	Status       string   `json:"status"`
	Check        string   `json:"check"`
	Evidence     string   `json:"evidence,omitempty"`
	Fingerprint  string   `json:"fingerprint,omitempty"`
}
type State struct {
	Schema int              `json:"schema"`
	Tasks  map[string]*Task `json:"tasks"`
}

func load(p string) (State, error) {
	s := State{1, map[string]*Task{}}
	b, e := os.ReadFile(p)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	e = json.Unmarshal(b, &s)
	if e == nil && (s.Schema != 1 || s.Tasks == nil) {
		e = fmt.Errorf("unsupported task schema")
	}
	if e == nil {
		e = validate(s)
	}
	return s, e
}
func validate(s State) error {
	seen := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		t := s.Tasks[id]
		if t == nil || t.ID != id {
			return fmt.Errorf("invalid dependency/task %s", id)
		}
		if seen[id] == 1 {
			return fmt.Errorf("dependency cycle at %s", id)
		}
		if seen[id] == 2 {
			return nil
		}
		seen[id] = 1
		for _, d := range t.Dependencies {
			if e := visit(d); e != nil {
				return e
			}
		}
		seen[id] = 2
		return nil
	}
	for id := range s.Tasks {
		if e := visit(id); e != nil {
			return e
		}
	}
	return nil
}
func save(p string, s State) error {
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	return store.Write(p, b)
}
func fingerprint(p string) (string, error) {
	c := exec.Command("git", "-C", p, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	b, e := c.Output()
	if e != nil {
		return "", e
	}
	h := sha256.New()
	names := strings.Split(string(b), "\x00")
	sort.Strings(names)
	for _, n := range names {
		if n == "" || strings.HasPrefix(n, ".project/") {
			continue
		}
		fmt.Fprintf(h, "%q\x00", n)
		path := filepath.Join(p, n)
		info, e := os.Lstat(path)
		if os.IsNotExist(e) {
			fmt.Fprint(h, "missing")
			continue
		}
		if e != nil {
			return "", e
		}
		if info.Mode()&os.ModeSymlink != 0 {
			v, e := os.Readlink(path)
			if e != nil {
				return "", e
			}
			fmt.Fprintf(h, "link:%q", v)
			continue
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("unsupported file %s", n)
		}
		f, e := os.Open(path)
		if e != nil {
			return "", e
		}
		fh := sha256.New()
		_, e = io.Copy(fh, f)
		f.Close()
		if e != nil {
			return "", e
		}
		fmt.Fprintf(h, "%x", fh.Sum(nil))
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func verified(s State, id, fp string) bool {
	t := s.Tasks[id]
	if t.Status != "verified" || t.Fingerprint != fp {
		return false
	}
	for _, d := range t.Dependencies {
		if !verified(s, d, fp) {
			return false
		}
	}
	return true
}
func ready(s State, t *Task, fp string) bool {
	for _, d := range t.Dependencies {
		if !verified(s, d, fp) {
			return false
		}
	}
	return true
}
func Run(p, group, op, id, title, deps, check string) error {
	dir := filepath.Join(p, ".project")
	path := filepath.Join(dir, "tasks.json")
	if _, e := os.Stat(path + ".lock"); e == nil {
		return fmt.Errorf("legacy lock exists; confirm no v0.3.0 process is running before removing empty directory %s.lock", path)
	}
	unlock, e := store.Lock(path + ".flock")
	if e != nil {
		return e
	}
	defer unlock()
	s, e := load(path)
	if e != nil {
		return e
	}
	fp, e := fingerprint(p)
	if e != nil {
		return e
	}
	keys := []string{}
	for k := range s.Tasks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if group == "context" {
		switch op {
		case "inspect", "reconcile":
			for _, k := range keys {
				t := s.Tasks[k]
				if t.Status == "verified" && !verified(s, k, fp) {
					fmt.Println(k, "stale evidence")
					if op == "reconcile" {
						t.Status = "pending"
					}
				}
			}
			fmt.Printf("Structured tasks: %d\n", len(keys))
			if op == "reconcile" {
				if e := save(path, s); e != nil {
					return e
				}
				return reconcileMarkdown(dir, s, fp)
			}
			return nil
		}
		return fmt.Errorf("unknown context command")
	}
	switch op {
	case "list", "next":
		for _, k := range keys {
			t := s.Tasks[k]
			status := t.Status
			if status == "verified" && !verified(s, k, fp) {
				status = "stale"
			}
			if op == "next" {
				if verified(s, k, fp) || !ready(s, t, fp) {
					continue
				}
				fmt.Println(k, t.Title)
				return nil
			}
			fmt.Printf("%s\t%s\t%s\n", k, status, t.Title)
		}
		if op == "next" {
			fmt.Println("No ready task")
		}
		return nil
	case "add":
		if id == "" || strings.ContainsAny(id, "/\\\n\r \t") || title == "" || check == "" || s.Tasks[id] != nil {
			return fmt.Errorf("unique --id, --title and --check required")
		}
		var ds []string
		if deps != "" {
			ds = strings.Split(deps, ",")
		}
		s.Tasks[id] = &Task{ID: id, Title: title, Dependencies: ds, Status: "pending", Check: check}
		if e = validate(s); e != nil {
			return e
		}
		return save(path, s)
	case "start", "verify":
		t := s.Tasks[id]
		if t == nil {
			return fmt.Errorf("unknown task")
		}
		if !ready(s, t, fp) {
			return fmt.Errorf("dependencies not verified for current source")
		}
		if op == "start" {
			t.Status = "active"
			return save(path, s)
		}
		fmt.Println("Executing explicitly requested check:", t.Check)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		c := process.Command(ctx, "bash", "-c", t.Check)
		c.Dir = p
		logdir := filepath.Join(dir, "evidence")
		if e := os.MkdirAll(logdir, 0700); e != nil {
			return e
		}
		log, e := os.CreateTemp(logdir, "run-*.log")
		if e != nil {
			return e
		}
		defer log.Close()
		c.Stdout = io.MultiWriter(os.Stdout, log)
		c.Stderr = io.MultiWriter(os.Stderr, log)
		err := c.Run()
		if e := log.Sync(); e != nil {
			return e
		}
		if e := log.Close(); e != nil {
			return e
		}
		after, e := fingerprint(p)
		if e != nil {
			return e
		}
		record := map[string]interface{}{"task": id, "command": t.Check, "time": time.Now().UTC(), "before": fp, "after": after, "success": err == nil && after == fp, "result": fmt.Sprint(err), "log": filepath.Base(log.Name())}
		raw, e := json.MarshalIndent(record, "", "  ")
		if e != nil {
			return e
		}
		if e = store.Write(log.Name()+".json", raw); e != nil {
			return e
		}
		t.Evidence = fmt.Sprintf("%s command=%q result=%v", time.Now().UTC().Format(time.RFC3339), t.Check, err)
		t.Evidence += " log=" + filepath.Base(log.Name())
		t.Fingerprint = fp
		t.Status = "pending"
		if err == nil && after == fp {
			t.Status = "verified"
		}
		if e = save(path, s); e != nil {
			return e
		}
		if err != nil {
			return err
		}
		if after != fp {
			return fmt.Errorf("source changed during check")
		}
		return nil
	}
	return fmt.Errorf("unknown task command")
}

// Eligible returns the approved task definition only when dependencies are current.
func Eligible(p, id string) (Task, error) {
	path := filepath.Join(p, ".project", "tasks.json")
	unlock, e := store.Lock(path + ".flock")
	if e != nil {
		return Task{}, e
	}
	defer unlock()
	s, e := load(path)
	if e != nil {
		return Task{}, e
	}
	fp, e := fingerprint(p)
	if e != nil {
		return Task{}, e
	}
	t := s.Tasks[id]
	if t == nil || !ready(s, t, fp) || verified(s, id, fp) {
		return Task{}, fmt.Errorf("task missing, blocked or already verified")
	}
	return *t, nil
}

// Board returns a read-only snapshot with effective dependency eligibility.
type BoardTask struct {
	Task
	Effective string
}

func Board(p string) ([]BoardTask, error) {
	s, e := load(filepath.Join(p, ".project", "tasks.json"))
	if e != nil {
		return nil, e
	}
	fp, e := fingerprint(p)
	if e != nil {
		return nil, e
	}
	out := []BoardTask{}
	for id, t := range s.Tasks {
		state := "ready"
		if verified(s, id, fp) {
			state = "verified"
		} else if !ready(s, t, fp) {
			state = "blocked"
		} else if t.Status == "verified" {
			state = "stale"
		} else if t.Status == "active" {
			state = "active"
		}
		out = append(out, BoardTask{*t, state})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
