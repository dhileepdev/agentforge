package engine

import (
	"agentforge/internal/store"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func reconcileMarkdown(dir string, s State, fp string) error {
	const begin = "<!-- agentforge:begin -->"
	const end = "<!-- agentforge:end -->"
	keys := []string{}
	for k := range s.Tasks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintln(&b, begin)
	fmt.Fprint(&b, "\n## Structured task snapshot\n\n")
	for _, k := range keys {
		t := s.Tasks[k]
		status := t.Status
		if status == "verified" && !verified(s, k, fp) {
			status = "stale"
		}
		fmt.Fprintf(&b, "- `%s`: %s — %s\n", k, status, strings.NewReplacer("\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;").Replace(t.Title))
	}
	fmt.Fprint(&b, "\n"+end)
	for _, name := range []string{"STATE.md", "TASKS.md", "HANDOFF.md"} {
		p := filepath.Join(dir, name)
		raw, e := os.ReadFile(p)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		v := string(raw)
		a, z := strings.Index(v, begin), strings.Index(v, end)
		if a < 0 && z < 0 {
			v = strings.TrimRight(v, "\n") + "\n\n" + b.String() + "\n"
		} else if a >= 0 && z > a && strings.Count(v, begin) == 1 && strings.Count(v, end) == 1 {
			v = v[:a] + b.String() + v[z+len(end):]
		} else {
			return fmt.Errorf("invalid managed markers in %s", p)
		}
		if e = store.Write(p, []byte(v)); e != nil {
			return e
		}
	}
	return nil
}
