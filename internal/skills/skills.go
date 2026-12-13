package skills

import (
	"agentforge/internal/store"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Baseline struct {
	Version string `json:"version"`
	Hash    string `json:"sha256"`
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func Run(home, p, op string) error {
	if op != "outdated" && op != "diff" && op != "upgrade" {
		return fmt.Errorf("unknown skills command")
	}
	v, e := os.ReadFile(filepath.Join(home, "VERSION"))
	if e != nil {
		return e
	}
	version := strings.TrimSpace(string(v))
	fmt.Println("Toolkit release:", version)
	dir := filepath.Join(p, ".project")
	unlock, e := store.Lock(filepath.Join(dir, "skills.flock"))
	if e != nil {
		return e
	}
	defer unlock()
	manifest := filepath.Join(dir, "skills-manifest.json")
	m := map[string]Baseline{}
	raw, e := os.ReadFile(manifest)
	if e == nil {
		if e = json.Unmarshal(raw, &m); e != nil {
			return e
		}
		if m == nil {
			return fmt.Errorf("null manifest")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	entries, e := os.ReadDir(filepath.Join(home, "skills"))
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		source := filepath.Join(home, "skills", entry.Name(), "SKILL.md")
		src, e := os.ReadFile(source)
		if e != nil {
			return e
		}
		for _, base := range []string{".agents", ".claude", ".cursor", ".gemini"} {
			rel := filepath.Join(base, "skills", entry.Name(), "SKILL.md")
			dst := filepath.Join(p, rel)
			b, e := os.ReadFile(dst)
			missing := os.IsNotExist(e)
			if e != nil && !missing {
				return e
			}
			old, known := m[rel]
			same := !missing && bytes.Equal(b, src)
			clean := known && !missing && hash(b) == old.Hash
			switch {
			case missing:
				fmt.Println("missing", rel)
			case same:
			case clean:
				fmt.Println("outdated", rel)
			case known && old.Hash == hash(src):
				fmt.Println("local customization (preserved)", rel)
			default:
				fmt.Println("drift/conflict (preserved)", rel)
			}
			if op == "diff" && !missing && !same {
				c := exec.Command("diff", "-u", dst, source)
				out, err := c.CombinedOutput()
				fmt.Print(string(out))
				if err != nil {
					if x, ok := err.(*exec.ExitError); !ok || x.ExitCode() != 1 {
						return err
					}
				}
			}
			if op == "upgrade" && (missing || same || clean) {
				if !same {
					if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
						return e
					}
					if e = store.Write(dst, src); e != nil {
						return e
					}
				}
				m[rel] = Baseline{version, hash(src)}
				data, e := json.MarshalIndent(m, "", "  ")
				if e != nil {
					return e
				}
				if e = store.Write(manifest, data); e != nil {
					return e
				}
			}
		}
	}
	return nil
}
