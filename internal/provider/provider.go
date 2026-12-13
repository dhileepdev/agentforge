// Package provider defines explicitly registered execution providers. It does
// not discover or load plugins from the filesystem.
package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"reflect"
	"regexp"
	"sort"
	"sync"

	"agentforge/internal/process"
)

type Mode string

const (
	ModeManual Mode = "manual"
	ModeCLI    Mode = "cli"
	ModeAPI    Mode = "api"
	ModeLocal  Mode = "local"
)

// Capabilities describe the effects a provider may have. They are reviewed
// metadata, not a sandbox; plugin implementations must be trusted code.
type Capabilities struct {
	Network         bool `json:"network"`
	Metered         bool `json:"metered"`
	HostCredentials bool `json:"host_credentials"`
	WorktreeRead    bool `json:"worktree_read"`
	WorktreeWrite   bool `json:"worktree_write"`
}

type Descriptor struct {
	ID           string       `json:"id"`
	Version      string       `json:"version"`
	Mode         Mode         `json:"mode"`
	Capabilities Capabilities `json:"capabilities"`
}

type Request struct {
	RunID    string
	Role     string
	Prompt   string
	Worktree string
}

// ArgsBuilder constructs argv for a registered CLI provider. Return arguments
// directly; implementations must not route prompts through a shell command.
type ArgsBuilder func(Request) ([]string, error)

// Plugin implementations run only after the containing run has been approved
// and started. Execute must honor context cancellation, write all output to
// output, and return when the context expires. Request contains only the
// reviewed run inputs. Descriptor must remain stable after registration.
// A plugin is trusted in-process code, not isolated code, and must be safe for
// concurrent descriptor lookups.
type Plugin interface {
	Descriptor() Descriptor
	Execute(context.Context, Request, io.Writer) error
}

type registration struct {
	plugin Plugin
	spec   Descriptor
}

type Registry struct {
	mu      sync.RWMutex
	plugins map[string]registration
}

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

func NewRegistry(plugins ...Plugin) (*Registry, error) {
	r := &Registry{plugins: make(map[string]registration, len(plugins))}
	for _, plugin := range plugins {
		if err := r.Register(plugin); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Registry) Register(plugin Plugin) error {
	if nilPlugin(plugin) {
		return errors.New("provider plugin is required")
	}
	spec := plugin.Descriptor()
	if err := ValidateDescriptor(spec); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.plugins[spec.ID]; exists {
		return fmt.Errorf("provider %q is already registered", spec.ID)
	}
	r.plugins[spec.ID] = registration{plugin: plugin, spec: spec}
	return nil
}

func nilPlugin(plugin Plugin) bool {
	if plugin == nil {
		return true
	}
	v := reflect.ValueOf(plugin)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// Resolve returns a provider only if its current declaration still matches
// the descriptor captured when it was registered.
func (r *Registry) Resolve(id string) (Plugin, Descriptor, error) {
	r.mu.RLock()
	entry, exists := r.plugins[id]
	r.mu.RUnlock()
	if !exists {
		return nil, Descriptor{}, fmt.Errorf("unknown provider %q", id)
	}
	current := entry.plugin.Descriptor()
	if err := ValidateDescriptor(current); err != nil {
		return nil, Descriptor{}, fmt.Errorf("provider %q descriptor invalid: %w", id, err)
	}
	if current != entry.spec {
		return nil, Descriptor{}, fmt.Errorf("provider %q descriptor changed; replan and approve again", id)
	}
	return entry.plugin, entry.spec, nil
}

func (r *Registry) Descriptors() []Descriptor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Descriptor, 0, len(r.plugins))
	for _, entry := range r.plugins {
		out = append(out, entry.spec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Executable reports local CLI binary presence without running the provider or
// inferring authentication state.
func (r *Registry) Executable(id string) (string, error) {
	plugin, spec, err := r.Resolve(id)
	if err != nil {
		return "", err
	}
	if spec.Mode != ModeCLI {
		return "", fmt.Errorf("provider %q is not a CLI provider", id)
	}
	cli, ok := plugin.(interface{ ExecutableName() string })
	if !ok {
		return "", fmt.Errorf("provider %q does not expose CLI executable presence", id)
	}
	return exec.LookPath(cli.ExecutableName())
}

func ValidateDescriptor(spec Descriptor) error {
	if !idPattern.MatchString(spec.ID) {
		return fmt.Errorf("invalid provider ID %q", spec.ID)
	}
	if !versionPattern.MatchString(spec.Version) {
		return fmt.Errorf("invalid provider version %q", spec.Version)
	}
	switch spec.Mode {
	case ModeManual, ModeCLI, ModeAPI, ModeLocal:
	default:
		return fmt.Errorf("invalid provider mode %q", spec.Mode)
	}
	if spec.Capabilities.Metered && !spec.Capabilities.Network {
		return errors.New("metered provider must declare network access")
	}
	if spec.Mode == ModeManual && spec.Capabilities != (Capabilities{}) {
		return errors.New("manual provider cannot declare execution capabilities")
	}
	if spec.Mode != ModeManual && !spec.Capabilities.WorktreeWrite {
		return errors.New("executable provider must declare worktree write access")
	}
	return nil
}

type cliPlugin struct {
	spec    Descriptor
	command string
	args    ArgsBuilder
}

func NewCLI(spec Descriptor, command string, args ArgsBuilder) (Plugin, error) {
	if spec.Mode != ModeCLI {
		return nil, errors.New("CLI plugin descriptor must use cli mode")
	}
	if command == "" || args == nil {
		return nil, errors.New("CLI command and argument builder are required")
	}
	if err := ValidateDescriptor(spec); err != nil {
		return nil, err
	}
	return &cliPlugin{spec: spec, command: command, args: args}, nil
}

func (p *cliPlugin) Descriptor() Descriptor { return p.spec }
func (p *cliPlugin) ExecutableName() string { return p.command }

func (p *cliPlugin) Execute(ctx context.Context, request Request, output io.Writer) error {
	if request.Worktree == "" {
		return errors.New("provider worktree is required")
	}
	args, err := p.args(request)
	if err != nil {
		return err
	}
	cmd := process.Command(ctx, p.command, args...)
	cmd.Dir = request.Worktree
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.Stdin = nil
	return cmd.Run()
}

type manualPlugin struct{}

func (manualPlugin) Descriptor() Descriptor {
	return Descriptor{ID: "manual", Version: "1.0.0", Mode: ModeManual}
}

func (manualPlugin) Execute(context.Context, Request, io.Writer) error {
	return errors.New("manual provider does not execute a process")
}

func DefaultRegistry() (*Registry, error) {
	cliCapabilities := Capabilities{
		Network: true, Metered: true, HostCredentials: true,
		WorktreeRead: true, WorktreeWrite: true,
	}
	makeCLI := func(id, command string, args ArgsBuilder) (Plugin, error) {
		return NewCLI(Descriptor{ID: id, Version: "1.0.0", Mode: ModeCLI, Capabilities: cliCapabilities}, command, args)
	}
	codex, err := makeCLI("codex", "codex", func(req Request) ([]string, error) {
		return []string{"exec", "--sandbox", "workspace-write", "--", req.Prompt}, nil
	})
	if err != nil {
		return nil, err
	}
	claude, err := makeCLI("claude", "claude", func(req Request) ([]string, error) {
		return []string{"-p", "--permission-mode", "default", "--", req.Prompt}, nil
	})
	if err != nil {
		return nil, err
	}
	gemini, err := makeCLI("gemini", "gemini", func(req Request) ([]string, error) {
		return []string{"--approval-mode", "default", "-p", req.Prompt}, nil
	})
	if err != nil {
		return nil, err
	}
	return NewRegistry(manualPlugin{}, codex, claude, gemini)
}
