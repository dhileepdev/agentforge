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
