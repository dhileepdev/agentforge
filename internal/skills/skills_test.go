package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreserve(t *testing.T) {
	h, p := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(h, "VERSION"), []byte("0.3.0"), 0600)
	src := filepath.Join(h, "skills/a")
	os.MkdirAll(src, 0700)
	os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("upstream"), 0600)
	if e := Run(h, p, "upgrade"); e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(p, ".agents/skills/a/SKILL.md")
	os.WriteFile(dst, []byte("custom"), 0600)
	if e := Run(h, p, "upgrade"); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(dst)
	if e != nil || string(b) != "custom" {
		t.Fatal("custom overwritten")
	}
}

func TestUpgradeBaseline(t *testing.T) {
	h, p := t.TempDir(), t.TempDir()
	src := filepath.Join(h, "skills/a/SKILL.md")
	os.MkdirAll(filepath.Dir(src), 0700)
	write := func(path, value string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(filepath.Join(h, "VERSION"), "1")
	write(src, "old")
	if e := Run(h, p, "upgrade"); e != nil {
		t.Fatal(e)
	}
	custom := filepath.Join(p, ".claude/skills/a/SKILL.md")
	write(custom, "custom")
	write(src, "new")
	write(filepath.Join(h, "VERSION"), "2")
	if e := Run(h, p, "upgrade"); e != nil {
		t.Fatal(e)
	}
	for path, want := range map[string]string{
		custom: "custom",
		filepath.Join(p, ".agents/skills/a/SKILL.md"):   "new",
		filepath.Join(p, ".opencode/skills/a/SKILL.md"): "new",
	} {
		b, e := os.ReadFile(path)
		if e != nil || string(b) != want {
			t.Fatalf("%s: %s %v", path, b, e)
		}
	}
}

func TestUpgradeRejectsSymlinkedSkillDirectory(t *testing.T) {
	h, p, outside := t.TempDir(), t.TempDir(), t.TempDir()
	src := filepath.Join(h, "skills", "a", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(src), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h, "VERSION"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("skill"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(p, ".opencode")); err != nil {
		t.Fatal(err)
	}
	if err := Run(h, p, "upgrade"); err == nil {
		t.Fatal("upgrade accepted symlinked OpenCode skill directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "skills", "a", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("skill was written outside the project: %v", err)
	}
}
