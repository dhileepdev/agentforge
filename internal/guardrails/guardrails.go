// Package guardrails installs and verifies the managed project policy used by
// supported assistants and binds project instructions to execution approvals.
package guardrails

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed PROJECT_GUARDRAILS.md INSTRUCTION_BLOCK.md
var embedded embed.FS

const (
	StartMarker = "<!-- agentforge:managed-instructions:start -->"
	EndMarker   = "<!-- agentforge:managed-instructions:end -->"
	MaxFileSize = 1 << 20
	MaxTotal    = 8 << 20
)

var entrypoints = []string{
	"AGENTS.md",
	".agentforge/AGENTS.md",
	"CLAUDE.md",
	"GEMINI.md",
	".cursor/rules/agentforge.mdc",
	".opencode/AGENTS.md",
	".opencode/skills/agentforge-guardrails/SKILL.md",
}

var required = []string{
	"AGENTS.md", ".agentforge/AGENTS.md", ".agentforge/PROJECT_GUARDRAILS.md",
	".project/CONTEXT.md", ".project/STATE.md", ".project/TASKS.md", ".project/HANDOFF.md", ".project/SECURITY_REGISTER.md",
	"CLAUDE.md", "GEMINI.md", ".cursor/rules/agentforge.mdc", ".opencode/AGENTS.md",
	".opencode/skills/agentforge-guardrails/SKILL.md",
	"docs/IDEA.md", "docs/PRD.md", "docs/AGENT_PLAN.md",
}

var requiredSkills = []string{
	".agents/skills/agent-planner/SKILL.md",
	".claude/skills/agent-planner/SKILL.md",
	".cursor/skills/agent-planner/SKILL.md",
	".gemini/skills/agent-planner/SKILL.md",
	".opencode/skills/agent-planner/SKILL.md",
}

// Baseline returns the canonical policy bytes compiled into AgentForge.
func Baseline() ([]byte, error) { return embedded.ReadFile("PROJECT_GUARDRAILS.md") }

// InstructionBlock returns the exact managed instruction block compiled into
// AgentForge. Bootstrap tooling appends it while preserving project content.
func InstructionBlock() ([]byte, error) { return embedded.ReadFile("INSTRUCTION_BLOCK.md") }

// ValidateProject rejects missing, altered, symlinked, or malformed managed
// guardrails. The canonical bytes come from the AgentForge installation.
func ValidateProject(project string) error {
	baseline, err := Baseline()
	if err != nil {
		return err
	}
	path := filepath.Join(project, ".agentforge", "PROJECT_GUARDRAILS.md")
	if err := regularFile(path); err != nil {
		return fmt.Errorf("guardrail policy: %w", err)
	}
	actual, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(actual) != string(baseline) {
		return errors.New("guardrail policy was modified; restore it with `agentforge init` before continuing")
	}
	block, err := InstructionBlock()
	if err != nil {
		return err
	}
	for _, name := range entrypoints {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := regularFile(path); err != nil {
			return fmt.Errorf("assistant instruction %s: %w", name, err)
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !hasManagedBlock(contents, block) {
			return fmt.Errorf("assistant instruction %s is missing or has an altered AgentForge guardrail block; restore it with `agentforge init`", name)
		}
	}
	for _, name := range required[3:] {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := regularProjectFile(project, name); err != nil {
			return fmt.Errorf("required project context %s: %w", name, err)
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(contents)) == "" {
			return fmt.Errorf("required project context %s is empty", name)
		}
	}
	for _, name := range requiredSkills {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := regularProjectFile(project, name); err != nil {
			return fmt.Errorf("required project skill %s: %w", name, err)
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(contents)) == "" {
			return fmt.Errorf("required project skill %s is empty", name)
		}
	}
	return nil
}

// Fingerprint hashes the complete bounded instruction set used by a run.
// Paths and content both participate, so rename, addition, removal, and edits
// invalidate the approval.
func Fingerprint(project string) (string, error) {
	if err := ValidateProject(project); err != nil {
		return "", err
	}
	files, err := instructionFiles(project)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var total int64
	for _, name := range files {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := regularFile(path); err != nil {
			return "", fmt.Errorf("instruction %s: %w", name, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if len(data) > MaxFileSize {
			return "", fmt.Errorf("instruction %s exceeds %d bytes", name, MaxFileSize)
		}
		total += int64(len(data))
		if total > MaxTotal {
			return "", fmt.Errorf("project instruction set exceeds %d bytes", MaxTotal)
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func instructionFiles(project string) ([]string, error) {
	seen := make(map[string]struct{})
	add := func(name string) {
		seen[filepath.ToSlash(name)] = struct{}{}
	}
	for _, name := range required {
		add(name)
	}
	for _, name := range requiredSkills {
		add(name)
	}
	for _, dir := range []string{
		"docs/decisions", ".project/sessions", ".agentforge/standards", ".agentforge/prompts",
		".agents/skills", ".claude/skills", ".cursor/skills", ".cursor/rules", ".gemini/skills",
		".opencode/skills",
	} {
		root := filepath.Join(project, filepath.FromSlash(dir))
		if _, err := os.Lstat(root); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		rootInfo, err := os.Lstat(root)
		if err != nil {
			return nil, err
		}
		if rootInfo.Mode()&os.ModeSymlink != 0 || !rootInfo.IsDir() {
			return nil, fmt.Errorf("instruction tree must be a regular directory: %s", root)
		}
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink in instruction tree: %s", path)
			}
			if entry.IsDir() {
				return nil
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("non-regular instruction file: %s", path)
			}
			name, err := filepath.Rel(project, path)
			if err != nil {
				return err
			}
			ext := strings.ToLower(filepath.Ext(name))
			if ext == ".md" || ext == ".mdc" {
				add(name)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var visited int
	err := filepath.WalkDir(project, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(project, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		visited++
		if visited > 50000 {
			return errors.New("project contains too many entries to safely enumerate assistant instructions")
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if isAssistantInstruction(rel) {
				return fmt.Errorf("symlinked assistant instruction: %s", rel)
			}
			return nil
		}
		if entry.IsDir() {
			base := strings.ToLower(entry.Name())
			if base == ".git" || base == "node_modules" || base == "vendor" || base == ".venv" || base == ".next" || base == "dist" || base == "build" || base == "target" {
				return filepath.SkipDir
			}
			if strings.Count(filepath.ToSlash(rel), "/") >= 32 {
				return fmt.Errorf("project nesting is too deep while locating assistant instructions: %s", rel)
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if isAssistantInstruction(rel) {
			add(rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	files := make([]string, 0, len(seen))
	for name := range seen {
		files = append(files, name)
	}
	sort.Strings(files)
	return files, nil
}

func regularProjectFile(project, name string) error {
	info, err := projectFileInfo(project, name)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", name)
	}
	return nil
}

func projectFileInfo(project, name string) (os.FileInfo, error) {
	rel := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(rel) || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("invalid project file path: %s", name)
	}
	parts := strings.Split(rel, string(filepath.Separator))
	current := project
	for _, part := range parts[:len(parts)-1] {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return nil, fmt.Errorf("unsafe project directory: %s", current)
		}
	}
	return os.Lstat(filepath.Join(project, rel))
}

func isAssistantInstruction(path string) bool {
	path = filepath.ToSlash(path)
	base := filepath.Base(path)
	if base == "AGENTS.md" || base == "CLAUDE.md" || base == "GEMINI.md" {
		return true
	}
	if strings.HasPrefix(path, ".opencode/skills/") || strings.Contains(path, "/.opencode/skills/") {
		return strings.EqualFold(filepath.Ext(path), ".md")
	}
	return (strings.HasPrefix(path, ".cursor/rules/") || strings.Contains(path, "/.cursor/rules/")) && strings.EqualFold(filepath.Ext(path), ".mdc")
}

func regularFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("must be a regular file, not a symlink or special file")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	resolvedAbs, err := filepath.Abs(resolved)
	if err != nil {
		return err
	}
	if filepath.Clean(resolvedAbs) != filepath.Clean(abs) {
		return errors.New("path traverses a symlink")
	}
	return nil
}

func hasManagedBlock(contents, block []byte) bool {
	s := string(contents)
	return strings.Count(s, StartMarker) == 1 && strings.Count(s, EndMarker) == 1 && strings.Contains(s, string(block))
}
