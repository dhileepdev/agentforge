package cli

import (
	"agentforge/internal/dashboard"
	"agentforge/internal/engine"
	"agentforge/internal/guardrails"
	"agentforge/internal/orchestrator"
	"agentforge/internal/skills"
	"agentforge/internal/store"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

var version = "0.5.1"

type Project struct {
	Path      string `json:"path"`
	Blueprint string `json:"blueprint,omitempty"`
}
type Registry map[string]Project

func registryPath() (string, error) {
	d := os.Getenv("AGENTFORGE_CONFIG_DIR")
	if d == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		d = filepath.Join(h, ".config", "agentforge")
	}
	return filepath.Join(d, "projects.json"), nil
}
func load() (Registry, error) {
	p, e := registryPath()
	if e != nil {
		return nil, e
	}
	b, e := os.ReadFile(p)
	r := Registry{}
	if os.IsNotExist(e) {
		return r, nil
	}
	if e != nil {
		return nil, e
	}
	e = json.Unmarshal(b, &r)
	if r == nil {
		return nil, errors.New("invalid null registry")
	}
	return r, e
}
func save(r Registry) error {
	p, e := registryPath()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), "registry-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	e = enc.Encode(r)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), p)
}
func git(p string, args ...string) (string, error) {
	b, e := exec.Command("git", append([]string{"-C", p}, args...)...).CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("git: %s: %w", strings.TrimSpace(string(b)), e)
	}
	return strings.TrimSpace(string(b)), nil
}
func projectPath(p string) (string, error) {
	a, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(a)
}
func sameProjectPath(a, b string) bool {
	left, err := projectPath(a)
	if err != nil {
		return false
	}
	right, err := projectPath(b)
	return err == nil && left == right
}
func register(name, p, b string) error {
	if name == "" || strings.ContainsAny(name, "/\\\n\r") {
		return errors.New("invalid project name")
	}
	a, e := projectPath(p)
	if e != nil {
		return e
	}
	root, e := git(a, "rev-parse", "--show-toplevel")
	if e != nil {
		return e
	}
	if root != a {
		return errors.New("register the repository root, not a subdirectory")
	}
	if e = validate(a); e != nil {
		return fmt.Errorf("project guardrails must pass before registration: %w", e)
	}
	rp, e := registryPath()
	if e != nil {
		return e
	}
	unlock, e := store.Lock(rp + ".flock")
	if e != nil {
		return e
	}
	defer unlock()
	r, e := load()
	if e != nil {
		return e
	}
	if old, ok := r[name]; ok {
		if old.Path != a {
			return errors.New("name already registered to another path")
		}
		if b == "" {
			b = old.Blueprint
		}
	}
	r[name] = Project{a, b}
	return save(r)
}
func resolve(s string) (string, error) {
	r, e := load()
	if e != nil {
		return "", e
	}
	if p, ok := r[s]; ok {
		return projectPath(p.Path)
	}
	return projectPath(s)
}
func home() (string, error) {
	if h := os.Getenv("AGENTFORGE_HOME"); h != "" {
		return filepath.Abs(h)
	}
	if executable, err := os.Executable(); err == nil {
		if h, err := findToolkitHome(executable); err == nil {
			return h, nil
		}
	}
	return "", errors.New("set AGENTFORGE_HOME to the toolkit directory, or install the complete AgentForge release archive")
}

func findToolkitHome(executable string) (string, error) {
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", err
	}
	executableDir := filepath.Dir(resolved)
	for _, root := range []string{executableDir, filepath.Clean(filepath.Join(executableDir, "..", "share", "agentforge"))} {
		complete := true
		for _, required := range []string{"scripts/bootstrap.sh", "scripts/sync-skills.sh", "internal/guardrails/PROJECT_GUARDRAILS.md"} {
			info, err := os.Stat(filepath.Join(root, required))
			if err != nil || !info.Mode().IsRegular() {
				complete = false
				break
			}
		}
		if complete {
			return root, nil
		}
	}
	return "", errors.New("release resources are missing")
}
func script(name string, args ...string) error {
	h, e := home()
	if e != nil {
		return e
	}
	c := exec.Command("bash", append([]string{filepath.Join(h, "scripts", name)}, args...)...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	return c.Run()
}

var required = []string{"AGENTS.md", ".agentforge/AGENTS.md", ".project/CONTEXT.md", ".project/STATE.md", ".project/TASKS.md", ".project/HANDOFF.md", ".project/SECURITY_REGISTER.md"}

func validate(p string) error {
	var missing []string
	for _, n := range required {
		b, e := os.ReadFile(filepath.Join(p, n))
		if e != nil || strings.TrimSpace(string(b)) == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing or empty: %s", strings.Join(missing, ", "))
	}
	return guardrails.ValidateProject(p)
}
func status(p string) error {
	branch, e := git(p, "rev-parse", "--abbrev-ref", "HEAD")
	if e != nil {
		branch = "unborn or unavailable"
	}
	sha, e := git(p, "rev-parse", "HEAD")
	if e != nil {
		sha = "unavailable"
	}
	dirty, e := git(p, "status", "--short")
	if e != nil {
		return e
	}
	fmt.Printf("Project: %s\nBranch: %s\nCommit: %s\nChanges:\n%s\n", p, branch, sha, dirty)
	if dirty == "" {
		fmt.Println("(clean)")
	}
	return validate(p)
}
func checkpoint(p, note string) error {
	if strings.TrimSpace(note) == "" {
		return errors.New("--note is required")
	}
	if e := validate(p); e != nil {
		return e
	}
	changes, e := git(p, "status", "--short")
	if e != nil {
		return e
	}
	sha, e := git(p, "rev-parse", "HEAD")
	if e != nil {
		sha = "unborn or unavailable"
	}
	branch, e := git(p, "symbolic-ref", "--short", "HEAD")
	if e != nil {
		branch = "detached or unavailable"
	}
	d := filepath.Join(p, ".project", "sessions")
	if e = os.MkdirAll(d, 0755); e != nil {
		return e
	}
	f, e := os.CreateTemp(d, time.Now().UTC().Format("20060102T150405Z")+"-*.md")
	if e != nil {
		return e
	}
	_, e = fmt.Fprintf(f, "# Session checkpoint\n\nBranch: %s\nCommit: %s\n\n## User-reported notes (not verified)\n%s\n\n## Git status before checkpoint\n```text\n%s\n```\n\nNo tests executed by AgentForge. Reconcile STATE.md, TASKS.md and HANDOFF.md before marking work verified.\n", branch, sha, note, changes)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	fmt.Println(f.Name())
	return nil
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `AgentForge — guarded AI-assisted engineering workflows

Usage:
  agentforge <command> [options]
  agentforge --help

Commands:
  init [options] <path>       Initialize a project with AgentForge guardrails
  register [options] <path>   Register an existing guarded project
  list                        List registered projects
  status [--all] [project]    Show project status and validate its guardrails
  resume [project]            Print the guarded session-resume instructions
  checkpoint --note <text>    Record an unverified session checkpoint
  validate [project]          Validate project context and managed instructions
  sync [project]              Synchronize supported assistant skills
  task|context|skills <op>    Run project planning and toolkit operations
  run <operation>             Plan and supervise an approved engineering run
  dashboard [--port <port>]   Start the local dashboard (default: 8765)
  doctor                      Check required tools and toolkit resources
  version                     Print the AgentForge version

Examples:
  agentforge init ./my-project
  agentforge validate ./my-project
  agentforge run plan --project ./my-project --task AF-001
  agentforge dashboard

Use "agentforge run --help" for run options. Project-specific commands accept
registered project names or filesystem paths; most default to the current directory.`)
}

func printRunHelp(w io.Writer) {
	fmt.Fprintln(w, `Usage:
  agentforge run <operation> [options]

Operations:
  plan        Create a reviewable execution plan
  show        Display a run and its revision fingerprint
  approve     Approve the current plan revision
  start       Execute an approved run
  submit      Bind a candidate commit to the run
  verify      Run the configured verification command
  review      Record human review of a verified candidate
  merge       Merge the approved candidate
  cancel      Cancel an active run
  recover     Inspect and recover interrupted operations
  list        List runs
  capabilities Show available provider capabilities
  abandon     Abandon a run
  cleanup     Remove run worktree data
  prune       Prune old run records with --yes

Options:
  --project <name-or-path>   Project to use (default ".")
  --id <run-id>              Run identifier
  --task <task-id>           Task identifier when planning
  --provider <name>          Provider (default "manual")
  --role <name>              Specialist role (default "backend-engineer")
  --prompt <text>            Additional approved task instructions
  --revision <fingerprint>   Revision shown by "run show"
  --candidate <commit>       Candidate commit shown by "run show"
  --timeout <seconds>        Execution timeout (default 300)
  --yes                      Explicitly confirm gated operations
  --allow-metered            Approve potential provider charges
  --sandbox-image <image>    Digest-pinned Docker verification image
  --days <count>             Retention days for prune (default 30)`)
}

func Run(args []string) error {
	if len(args) == 0 {
		printHelp(os.Stdout)
		return nil
	}
	cmd := args[0]
	a := args[1:]
	if cmd == "--help" || cmd == "-h" || cmd == "help" {
		printHelp(os.Stdout)
		return nil
	}
	if cmd == "run" && len(a) == 1 && (a[0] == "--help" || a[0] == "-h") {
		printRunHelp(os.Stdout)
		return nil
	}
	switch cmd {
	case "dashboard":
		f := flag.NewFlagSet("dashboard", flag.ContinueOnError)
		port := f.String("port", "8765", "loopback port")
		if e := f.Parse(a); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("unexpected arguments")
		}
		rp, e := registryPath()
		if e != nil {
			return e
		}
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		return dashboard.Serve(*port, filepath.Dir(rp), exe)
	case "run":
		return runAgent(a)
	case "task", "context", "skills":
		if len(a) < 1 {
			return errors.New("provide subcommand")
		}
		f := flag.NewFlagSet(cmd, flag.ContinueOnError)
		project := f.String("project", ".", "project name or path")
		id := f.String("id", "", "task ID")
		title := f.String("title", "", "task title")
		deps := f.String("deps", "", "comma-separated dependencies")
		check := f.String("check", "", "verification shell command")
		if e := f.Parse(a[1:]); e != nil {
			return e
		}
		if f.NArg() != 0 {
			return errors.New("unexpected arguments")
		}
		p, e := resolve(*project)
		if e != nil {
			return e
		}
		if e = validate(p); e != nil {
			return e
		}
		if cmd == "skills" {
			h, e := home()
			if e != nil {
				return e
			}
			return skills.Run(h, p, a[0])
		}
		return engine.Run(p, cmd, a[0], *id, *title, *deps, *check)
	case "version":
		fmt.Println(version)
		return nil
	case "doctor":
		for _, x := range []string{"git", "bash"} {
			p, e := exec.LookPath(x)
			if e != nil {
				return e
			}
			fmt.Println(x, p)
		}
		h, e := home()
		if e != nil {
			return e
		}
		for _, n := range []string{"bootstrap.sh", "sync-skills.sh"} {
			if _, e = os.Stat(filepath.Join(h, "scripts", n)); e != nil {
				return e
			}
		}
		fmt.Println("Toolkit:", h)
		return nil
	case "list":
		r, e := load()
		if e != nil {
			return e
		}
		keys := []string{}
		for k := range r {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("%s\t%s\t%s\n", k, r[k].Blueprint, r[k].Path)
		}
		return nil
	case "init", "register":
		f := flag.NewFlagSet(cmd, flag.ContinueOnError)
		name := f.String("name", "", "registry name")
		b := f.String("blueprint", "web-app", "blueprint")
		if e := f.Parse(a); e != nil {
			return e
		}
		if f.NArg() != 1 {
			return errors.New("provide one project path (flags before path)")
		}
		p := f.Arg(0)
		if *name == "" {
			*name = filepath.Base(filepath.Clean(p))
			if *name == "." {
				abs, e := filepath.Abs(p)
				if e != nil {
					return e
				}
				*name = filepath.Base(abs)
			}
		}
		if cmd == "init" {
			r, e := load()
			if e != nil {
				return e
			}
			if old, ok := r[*name]; ok {
				if !sameProjectPath(old.Path, p) {
					return errors.New("registry name conflict")
				}
			}
			if e = script("bootstrap.sh", p, *b); e != nil {
				return e
			}
			return register(*name, p, *b)
		}
		return register(*name, p, "")
	case "status", "resume", "checkpoint", "validate", "sync":
		if cmd == "status" && len(a) == 1 && a[0] == "--all" {
			r, e := load()
			if e != nil {
				return e
			}
			keys := []string{}
			for k := range r {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			var failures []error
			for _, k := range keys {
				fmt.Println(k)
				if e = status(r[k].Path); e != nil {
					fmt.Println(e)
					failures = append(failures, e)
				}
				if e = engine.Run(r[k].Path, "context", "inspect", "", "", "", ""); e != nil {
					failures = append(failures, e)
				}
			}
			return errors.Join(failures...)
		}
		f := flag.NewFlagSet(cmd, flag.ContinueOnError)
		note := f.String("note", "", "session notes")
		if e := f.Parse(a); e != nil {
			return e
		}
		if f.NArg() > 1 {
			return errors.New("provide at most one project name or path")
		}
		s := "."
		if f.NArg() == 1 {
			s = f.Arg(0)
		}
		p, e := resolve(s)
		if e != nil {
			return e
		}
		switch cmd {
		case "status":
			return status(p)
		case "validate":
			if e = validate(p); e != nil {
				return e
			}
			fmt.Println("Context structure valid; implementation not verified")
			return nil
		case "sync":
			return script("sync-skills.sh", p)
		case "checkpoint":
			return checkpoint(p, *note)
		case "resume":
			if e = validate(p); e != nil {
				return e
			}
			fmt.Printf("Project root: %s\nRead AGENTS.md and .agentforge/prompts/resume-session.md. Inspect .project/STATE.md, TASKS.md, HANDOFF.md and latest session checkpoints. Reconcile Git and actual tests before selecting the next approved task. Do not advance unverified prerequisites.\n", p)
			return nil
		}
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func runAgent(a []string) error {
	if len(a) == 0 {
		return errors.New("run plan|show|approve|start|submit|verify|review|merge|cancel|recover|list|capabilities|abandon|cleanup|prune")
	}
	f := flag.NewFlagSet("run", flag.ContinueOnError)
	project := f.String("project", ".", "project")
	id := f.String("id", "", "run ID")
	task := f.String("task", "", "task ID")
	provider := f.String("provider", "manual", "provider")
	role := f.String("role", "backend-engineer", "specialist")
	prompt := f.String("prompt", "", "approved task instructions")
	revision := f.String("revision", "", "run revision shown by run show")
	candidate := f.String("candidate", "", "candidate commit shown by run show")
	timeout := f.Int("timeout", 300, "seconds")
	yes := f.Bool("yes", false, "explicit approval")
	allowMetered := f.Bool("allow-metered", false, "explicitly approve potential metered provider charges")
	sandbox := f.String("sandbox-image", "", "digest-pinned Docker verification image")
	days := f.Int("days", 30, "log retention days")
	if e := f.Parse(a[1:]); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	if *allowMetered && a[0] != "approve" {
		return errors.New("--allow-metered is only valid with run approve")
	}
	rp, e := registryPath()
	if e != nil {
		return e
	}
	root, e := filepath.Abs(filepath.Join(filepath.Dir(rp), "runs"))
	if e != nil {
		return e
	}
	switch a[0] {
	case "plan":
		p, e := resolve(*project)
		if e != nil {
			return e
		}
		if e = validate(p); e != nil {
			return e
		}
		t, e := engine.Eligible(p, *task)
		if e != nil {
			return e
		}
		h, e := home()
		if e != nil {
			return e
		}
		if !regexp.MustCompile(`^[a-z-]+$`).MatchString(*role) {
			return errors.New("invalid role")
		}
		skill, e := os.ReadFile(filepath.Join(h, "skills", *role, "SKILL.md"))
		if e != nil {
			return e
		}
		r, e := orchestrator.PlanSandbox(root, p, *task, *provider, *role, "Read project AGENTS.md. Task: "+t.Title+"\n"+*prompt+"\nSpecialist instructions:\n"+string(skill), t.Check, *timeout, *sandbox)
		if e == nil {
			fmt.Println(r.ID)
		}
		return e
	case "list":
		entries, e := os.ReadDir(root)
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		for _, entry := range entries {
			if r, e := orchestrator.Show(root, entry.Name()); e == nil {
				fmt.Println(r.ID, r.Status, r.Project, r.Task)
			}
		}
		return nil
	case "show":
		r, e := orchestrator.Show(root, *id)
		if e != nil {
			return e
		}
		view := struct {
			orchestrator.Run
			Revision string
		}{Run: r, Revision: orchestrator.RevisionFingerprint(r)}
		b, e := json.MarshalIndent(view, "", "  ")
		fmt.Println(string(b))
		return e
	case "capabilities":
		orchestrator.Capabilities()
		return nil
	case "prune":
		if !*yes {
			return errors.New("explicit --yes required")
		}
		return orchestrator.Prune(root, *days)
	case "approve", "merge", "cleanup", "abandon":
		if !*yes {
			return errors.New("explicit --yes required after human review")
		}
	}
	if a[0] == "start" {
		r, e := orchestrator.Show(root, *id)
		if e != nil {
			return e
		}
		t, e := engine.Eligible(r.Project, r.Task)
		if e != nil {
			return e
		}
		if t.Check != r.Check {
			return errors.New("task check changed; replan")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return orchestrator.ExecuteAtRevisionWithApproval(ctx, root, *id, a[0], *revision, *candidate, orchestrator.ApprovalOptions{AllowMetered: *allowMetered})
}
