package provider

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

type fakePlugin struct {
	spec Descriptor
	run  func(context.Context, Request, io.Writer) error
}

func (p *fakePlugin) Descriptor() Descriptor { return p.spec }
func (p *fakePlugin) Execute(ctx context.Context, req Request, out io.Writer) error {
	if p.run != nil {
		return p.run(ctx, req, out)
	}
	_, err := io.WriteString(out, "ok")
	return err
}

func TestRegistrySupportsDeclaredModesAndKeepsDescriptor(t *testing.T) {
	for _, mode := range []Mode{ModeCLI, ModeAPI, ModeLocal} {
		p := &fakePlugin{spec: Descriptor{
			ID: string(mode) + "-test", Version: "1.0.0", Mode: mode,
			Capabilities: Capabilities{Network: true, Metered: true, HostCredentials: true, WorktreeRead: true, WorktreeWrite: true},
		}}
		r, err := NewRegistry(p)
		if err != nil {
			t.Fatal(err)
		}
		got, spec, err := r.Resolve(p.spec.ID)
		if err != nil || got != p || spec != p.spec {
			t.Fatalf("Resolve(%s) = (%v, %+v, %v)", mode, got, spec, err)
		}
	}
}

func TestRegistryRejectsInvalidAndDuplicateDescriptors(t *testing.T) {
	valid := Descriptor{ID: "demo", Version: "1.0.0", Mode: ModeAPI, Capabilities: Capabilities{Network: true, WorktreeWrite: true}}
	for _, spec := range []Descriptor{
		{ID: "../bad", Version: "1.0.0", Mode: ModeCLI, Capabilities: Capabilities{WorktreeWrite: true}},
		{ID: "bad-version", Version: "latest", Mode: ModeCLI, Capabilities: Capabilities{WorktreeWrite: true}},
		{ID: "metered", Version: "1.0.0", Mode: ModeAPI, Capabilities: Capabilities{Metered: true, WorktreeWrite: true}},
		{ID: "manual", Version: "1.0.0", Mode: ModeManual, Capabilities: Capabilities{Network: true}},
		{ID: "no-write", Version: "1.0.0", Mode: ModeLocal},
	} {
		if err := ValidateDescriptor(spec); err == nil {
			t.Fatalf("accepted invalid descriptor %+v", spec)
		}
	}
	r, err := NewRegistry(&fakePlugin{spec: valid})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Register(&fakePlugin{spec: valid}); err == nil {
		t.Fatal("duplicate provider registration accepted")
	}
	if _, err := NewRegistry(nil); err == nil {
		t.Fatal("nil plugin accepted")
	}
	var nilPlugin *fakePlugin
	if _, err := NewRegistry(nilPlugin); err == nil {
		t.Fatal("typed nil plugin accepted")
	}
}

func TestResolveRejectsDescriptorDrift(t *testing.T) {
	p := &fakePlugin{spec: Descriptor{ID: "api", Version: "1.0.0", Mode: ModeAPI, Capabilities: Capabilities{Network: true, WorktreeWrite: true}}}
	r, err := NewRegistry(p)
	if err != nil {
		t.Fatal(err)
	}
	p.spec.Capabilities.Metered = true
	if _, _, err := r.Resolve("api"); err == nil || !strings.Contains(err.Error(), "descriptor changed") {
		t.Fatalf("descriptor drift was accepted: %v", err)
	}
}

func TestPluginReceivesCancellationAndOnlyWritesToProvidedOutput(t *testing.T) {
	p := &fakePlugin{spec: Descriptor{ID: "local", Version: "1.0.0", Mode: ModeLocal, Capabilities: Capabilities{WorktreeWrite: true}}, run: func(ctx context.Context, req Request, out io.Writer) error {
		if req.Prompt != "approved prompt" || req.Worktree != "/approved/worktree" {
			return errors.New("unexpected request")
		}
		<-ctx.Done()
		return ctx.Err()
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var output bytes.Buffer
	go func() {
		done <- p.Execute(ctx, Request{Prompt: "approved prompt", Worktree: "/approved/worktree"}, &output)
	}()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute error = %v, want context canceled", err)
	}
}

func TestCLIPluginPassesPromptAsArgumentAndUsesProvidedWorktree(t *testing.T) {
	if _, err := NewCLI(Descriptor{ID: "bad", Version: "1.0.0", Mode: ModeAPI, Capabilities: Capabilities{Network: true, WorktreeWrite: true}}, "echo", func(Request) ([]string, error) { return nil, nil }); err == nil {
		t.Fatal("CLI plugin accepted a non-CLI descriptor")
	}
	if _, err := NewCLI(Descriptor{ID: "cli", Version: "1.0.0", Mode: ModeCLI, Capabilities: Capabilities{WorktreeWrite: true}}, "", func(Request) ([]string, error) { return nil, nil }); err == nil {
		t.Fatal("CLI plugin accepted an empty command")
	}
	p, err := NewCLI(Descriptor{ID: "echo", Version: "1.0.0", Mode: ModeCLI, Capabilities: Capabilities{WorktreeWrite: true}}, "echo", func(req Request) ([]string, error) {
		return []string{req.Prompt}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := p.Execute(context.Background(), Request{Prompt: "$(touch marker); still data", Worktree: t.TempDir()}, &output); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(output.String()); got != "$(touch marker); still data" {
		t.Fatalf("CLI output = %q", got)
	}
}

func TestRegistryExecutableUsesRegisteredCommandNotProviderID(t *testing.T) {
	p, err := NewCLI(Descriptor{ID: "friendly-name", Version: "1.0.0", Mode: ModeCLI, Capabilities: Capabilities{WorktreeWrite: true}}, "echo", func(Request) ([]string, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Executable("friendly-name")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got) != "echo" {
		t.Fatalf("executable = %q, want echo", got)
	}
	if _, err := r.Executable("manual"); err == nil {
		t.Fatal("manual provider exposed an executable")
	}
}
