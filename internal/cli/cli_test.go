package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSameProjectPathResolvesSymlinkAliases(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "project-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if !sameProjectPath(root, alias) {
		t.Fatal("symlink alias was treated as a different project path")
	}
}

func TestFindToolkitHomeFromReleaseArchive(t *testing.T) {
	root := t.TempDir()
	writeToolkitFixture(t, root)
	executable := filepath.Join(root, "agentforge")
	if err := os.WriteFile(executable, []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := findToolkitHome(executable)
	if err != nil {
		t.Fatalf("findToolkitHome() error = %v", err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("findToolkitHome() = %q, want %q", got, want)
	}
}

func TestFindToolkitHomeFromHomebrewFormula(t *testing.T) {
	keg := t.TempDir()
	resources := filepath.Join(keg, "share", "agentforge")
	writeToolkitFixture(t, resources)
	executableDir := filepath.Join(keg, "bin")
	if err := os.MkdirAll(executableDir, 0755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(executableDir, "agentforge")
	if err := os.WriteFile(executable, []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	got, err := findToolkitHome(executable)
	if err != nil {
		t.Fatalf("findToolkitHome() error = %v", err)
	}
	want, err := filepath.EvalSymlinks(resources)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("findToolkitHome() = %q, want %q", got, want)
	}
}

func TestFindToolkitHomeRejectsBinaryOnlyInstall(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "agentforge")
	if err := os.WriteFile(executable, []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := findToolkitHome(executable); err == nil {
		t.Fatal("findToolkitHome() accepted an archive without toolkit resources")
	}
}

func writeToolkitFixture(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"scripts/bootstrap.sh", "scripts/sync-skills.sh", "internal/guardrails/PROJECT_GUARDRAILS.md"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
