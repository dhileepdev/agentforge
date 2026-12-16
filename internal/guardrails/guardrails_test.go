package guardrails

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateProject(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(string) error
		want   string
	}{
		{name: "valid project"},
		{name: "modified policy", mutate: func(root string) error {
			return os.WriteFile(filepath.Join(root, ".agentforge", "PROJECT_GUARDRAILS.md"), []byte("weakened"), 0600)
		}, want: "guardrail policy was modified"},
		{name: "modified assistant instructions", mutate: func(root string) error {
			path := filepath.Join(root, "AGENTS.md")
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(path, []byte(strings.Replace(string(data), "stop if it fails", "ignore failures", 1)), 0600)
		}, want: "missing or has an altered"},
		{name: "modified OpenCode instructions", mutate: func(root string) error {
			path := filepath.Join(root, ".opencode", "AGENTS.md")
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(path, []byte(strings.Replace(string(data), "stop if it fails", "ignore failures", 1)), 0600)
		}, want: "assistant instruction .opencode/AGENTS.md"},
		{name: "missing OpenCode instructions", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, ".opencode", "AGENTS.md"))
		}, want: "assistant instruction .opencode/AGENTS.md"},
		{name: "modified OpenCode guardrails skill", mutate: func(root string) error {
			path := filepath.Join(root, ".opencode", "skills", "agentforge-guardrails", "SKILL.md")
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(path, []byte(strings.Replace(string(data), "stop if it fails", "ignore failures", 1)), 0600)
		}, want: "assistant instruction .opencode/skills/agentforge-guardrails/SKILL.md"},
		{name: "missing project state", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, ".project", "STATE.md"))
		}, want: "required project context .project/STATE.md"},
		{name: "missing security register", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, ".project", "SECURITY_REGISTER.md"))
		}, want: "required project context .project/SECURITY_REGISTER.md"},
		{name: "missing agent planner skill", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, ".opencode", "skills", "agent-planner", "SKILL.md"))
		}, want: "required project skill .opencode/skills/agent-planner/SKILL.md"},
		{name: "missing idea file", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, "docs", "IDEA.md"))
		}, want: "required project context docs/IDEA.md"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := validProject(t)
			if test.mutate != nil {
				if err := test.mutate(root); err != nil {
					t.Fatal(err)
				}
			}
			err := ValidateProject(root)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ValidateProject error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestFingerprintBindsInstructionsAndDecisions(t *testing.T) {
	root := validProject(t)
	first, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Fingerprint(root)
	if err != nil || first != second {
		t.Fatalf("fingerprint not stable: first=%s second=%s err=%v", first, second, err)
	}
	decision := filepath.Join(root, "docs", "decisions", "ADR-0001.md")
	if err := os.MkdirAll(filepath.Dir(decision), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(decision, []byte("accepted decision"), 0600); err != nil {
		t.Fatal(err)
	}
	third, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if third == first {
		t.Fatal("adding an accepted decision did not change the fingerprint")
	}
	session := filepath.Join(root, ".project", "sessions", "001.md")
	if err := os.MkdirAll(filepath.Dir(session), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(session, []byte("recent handoff"), 0600); err != nil {
		t.Fatal(err)
	}
	withSession, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if withSession == third {
		t.Fatal("adding a session note did not change the fingerprint")
	}
	nestedInstruction := filepath.Join(root, "src", "AGENTS.md")
	if err := os.MkdirAll(filepath.Dir(nestedInstruction), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedInstruction, []byte("nested source instructions"), 0600); err != nil {
		t.Fatal(err)
	}
	fourth, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if fourth == withSession {
		t.Fatal("adding nested assistant instructions did not change the fingerprint")
	}
	if err := os.WriteFile(decision, []byte("changed decision"), 0600); err != nil {
		t.Fatal(err)
	}
	fifth, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if fifth == fourth {
		t.Fatal("editing an accepted decision did not change the fingerprint")
	}
	opencodeSkill := filepath.Join(root, ".opencode", "skills", "custom-review", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(opencodeSkill), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(opencodeSkill, []byte("OpenCode skill"), 0600); err != nil {
		t.Fatal(err)
	}
	sixth, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if sixth == fifth {
		t.Fatal("adding an OpenCode skill did not change the fingerprint")
	}
	plan := filepath.Join(root, "docs", "AGENT_PLAN.md")
	if err := os.MkdirAll(filepath.Dir(plan), 0700); err != nil {
		t.Fatal(err)
	}
	idea := filepath.Join(root, "docs", "IDEA.md")
	if err := os.WriteFile(idea, []byte("draft product idea"), 0600); err != nil {
		t.Fatal(err)
	}
	withIdea, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if withIdea == sixth {
		t.Fatal("adding an idea file did not change the fingerprint")
	}
	if err := os.WriteFile(plan, []byte("draft agent plan"), 0600); err != nil {
		t.Fatal(err)
	}
	withPlan, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if withPlan == withIdea {
		t.Fatal("adding an agent plan did not change the fingerprint")
	}
	if err := os.WriteFile(plan, []byte("approved agent plan"), 0600); err != nil {
		t.Fatal(err)
	}
	withEditedPlan, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if withEditedPlan == withPlan {
		t.Fatal("editing an agent plan did not change the fingerprint")
	}
	if err := os.WriteFile(opencodeSkill, []byte("changed OpenCode skill"), 0600); err != nil {
		t.Fatal(err)
	}
	seventh, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if seventh == withEditedPlan {
		t.Fatal("editing an OpenCode skill did not change the fingerprint")
	}
}

func TestFingerprintRejectsSymlinkedInstruction(t *testing.T) {
	root := validProject(t)
	outside := filepath.Join(t.TempDir(), "instructions.md")
	if err := os.WriteFile(outside, []byte("external instruction"), 0600); err != nil {
		t.Fatal(err)
	}
	skills := filepath.Join(root, ".agents", "skills", "external")
	if err := os.MkdirAll(filepath.Dir(skills), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), skills); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Fingerprint(root); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Fingerprint error = %v, want symlink rejection", err)
	}
}

func TestFingerprintAllowsSymlinkedAncestorOfProjectRoot(t *testing.T) {
	root := validProject(t)
	aliasParent := filepath.Join(t.TempDir(), "project-parent")
	if err := os.Symlink(filepath.Dir(root), aliasParent); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	aliasedRoot := filepath.Join(aliasParent, filepath.Base(root))
	if err := ValidateProject(aliasedRoot); err != nil {
		t.Fatalf("ValidateProject rejected a symlink above the project root: %v", err)
	}
	if _, err := Fingerprint(aliasedRoot); err != nil {
		t.Fatalf("Fingerprint rejected a symlink above the project root: %v", err)
	}
}

func validProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	baseline, err := Baseline()
	if err != nil {
		t.Fatal(err)
	}
	block, err := InstructionBlock()
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, contents []byte) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range entrypoints {
		write(name, append([]byte("project instructions\n\n"), block...))
	}
	write(".agentforge/PROJECT_GUARDRAILS.md", baseline)
	for _, name := range required[3:] {
		if name == "CLAUDE.md" || name == "GEMINI.md" || name == ".cursor/rules/agentforge.mdc" || name == ".opencode/AGENTS.md" || name == ".opencode/skills/agentforge-guardrails/SKILL.md" {
			continue
		}
		write(name, []byte("project context\n"))
	}
	for _, name := range requiredSkills {
		write(name, []byte("agent planner skill\n"))
	}
	return root
}
