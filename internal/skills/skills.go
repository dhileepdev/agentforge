package skills

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

// Drift is measured against the installed toolkit release, never overwritten implicitly.
func Run(home, p, op string) error {
	if op != "outdated" && op != "diff" && op != "upgrade" {
		return fmt.Errorf("unknown skills command")
	}
	v, e := os.ReadFile(filepath.Join(home, "VERSION"))
	if e != nil {
		return e
	}
	fmt.Printf("Toolkit release: %s\n", v)
	entries, e := os.ReadDir(filepath.Join(home, "skills"))
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		src, e := os.ReadFile(filepath.Join(home, "skills", entry.Name(), "SKILL.md"))
		if e != nil {
			return e
		}
		for _, base := range []string{".agents", ".claude", ".cursor", ".gemini"} {
			dst := filepath.Join(p, base, "skills", entry.Name(), "SKILL.md")
			b, e := os.ReadFile(dst)
			if os.IsNotExist(e) {
				fmt.Println("missing", dst)
				if op == "upgrade" {
					if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
						return e
					}
					f, e := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
					if e != nil {
						return e
					}
					_, e = f.Write(src)
					f.Close()
					if e != nil {
						return e
					}
				}
				continue
			}
			if e != nil {
				return e
			}
			if !bytes.Equal(b, src) {
				fmt.Println("drift (preserved)", dst)
				if op == "diff" {
					fmt.Printf("local sha256=%x upstream sha256=%x\n", sha256.Sum256(b), sha256.Sum256(src))
				}
			}
		}
	}
	return nil
}
