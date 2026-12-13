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
		{name: "missing project state", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, ".project", "STATE.md"))
		}, want: "required project context .project/STATE.md"},
		{name: "missing security register", mutate: func(root string) error {
			return os.Remove(filepath.Join(root, ".project", "SECURITY_REGISTER.md"))
		}, want: "required project context .project/SECURITY_REGISTER.md"},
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
		if name == "CLAUDE.md" || name == "GEMINI.md" || name == ".cursor/rules/agentforge.mdc" {
			continue
		}
		write(name, []byte("project context\n"))
	}
	return root
}
