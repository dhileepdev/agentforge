package dashboard

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"agentforge/internal/store"
)

const operationRecordLimit = 16 * 1024

var operationIDRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Operation struct {
	Schema   int        `json:"schema"`
	ID       string     `json:"id"`
	RunID    string     `json:"run_id,omitempty"`
	Action   string     `json:"action"`
	Status   string     `json:"status"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
	Message  string     `json:"message,omitempty"`
}

func (s *Server) operationRoot() string {
	return filepath.Join(s.config, "dashboard", "operations")
}

func (s *Server) ensureOperationRoot() error {
	if err := os.MkdirAll(s.operationRoot(), 0700); err != nil {
		return err
	}
	return os.Chmod(s.operationRoot(), 0700)
}

func (s *Server) saveOperation(op Operation) error {
	if !operationIDRE.MatchString(op.ID) {
		return fmt.Errorf("invalid operation ID")
	}
	if op.Schema != 1 {
		return fmt.Errorf("unsupported operation journal schema")
	}
	if err := s.ensureOperationRoot(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(op, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > operationRecordLimit {
		return fmt.Errorf("operation record exceeds size limit")
	}
	return store.Write(filepath.Join(s.operationRoot(), op.ID+".json"), b)
}

func (s *Server) readOperation(id string) (Operation, error) {
	var op Operation
	if !operationIDRE.MatchString(id) {
		return op, fmt.Errorf("invalid operation ID")
	}
	p := filepath.Join(s.operationRoot(), id+".json")
	st, err := os.Lstat(p)
	if err != nil {
		return op, err
	}
	if !st.Mode().IsRegular() {
		return op, fmt.Errorf("operation journal entry is not a regular file")
	}
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return op, err
	}
	defer f.Close()
	st, err = f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return op, fmt.Errorf("operation journal entry is not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, operationRecordLimit+1))
	if err != nil {
		return op, err
	}
	if len(b) > operationRecordLimit {
		return op, fmt.Errorf("operation journal entry exceeds size limit")
	}
	if err = json.Unmarshal(b, &op); err != nil {
		return op, err
	}
	if op.ID != id || !operationIDRE.MatchString(op.ID) {
		return op, fmt.Errorf("operation journal ID mismatch")
	}
	if op.Schema != 1 {
		return op, fmt.Errorf("unsupported operation journal schema")
	}
	switch op.Status {
	case "running", "succeeded", "failed", "interrupted":
	default:
		return op, fmt.Errorf("invalid operation status")
	}
	return op, nil
}

func (s *Server) loadOperations() ([]Operation, error) {
	entries, err := os.ReadDir(s.operationRoot())
	if os.IsNotExist(err) {
		return []Operation{}, nil
	}
	if err != nil {
		return nil, err
	}
	operations := make([]Operation, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !operationIDRE.MatchString(id) {
			continue
		}
		op, err := s.readOperation(id)
		if err != nil {
			return nil, fmt.Errorf("read operation %s: %w", id, err)
		}
		operations = append(operations, op)
	}
	sort.Slice(operations, func(i, j int) bool {
		if operations[i].Started.Equal(operations[j].Started) {
			return operations[i].ID > operations[j].ID
		}
		return operations[i].Started.After(operations[j].Started)
	})
	return operations, nil
}

// recoverOperations marks abandoned journal entries interrupted only after the
// per-operation lock proves that no live dashboard process still owns them.
func (s *Server) recoverOperations() error {
	s.journalMu.Lock()
	defer s.journalMu.Unlock()
	if err := s.ensureOperationRoot(); err != nil {
		return err
	}
	operations, err := s.loadOperations()
	if err != nil {
		return err
	}
	for _, op := range operations {
		if op.Status != "running" {
			continue
		}
		unlock, acquired, err := store.TryLock(filepath.Join(s.operationRoot(), op.ID+".lock"))
		if err != nil {
			return err
		}
		if !acquired {
			continue
		}
		current, err := s.readOperation(op.ID)
		if err == nil && current.Status == "running" {
			current.Status = "interrupted"
			finished := time.Now().UTC()
			current.Finished = &finished
			current.Message = "Dashboard stopped before recording the operation result. Inspect the run before retrying."
			err = s.saveOperation(current)
		}
		unlock()
		if err != nil {
			return err
		}
	}
	operations, err = s.loadOperations()
	if err == nil {
		for _, op := range operations {
			if op.Status == "running" {
				continue
			}
			s.mu.Lock()
			s.result = op.Message
			s.mu.Unlock()
			break
		}
	}
	return err
}

func operationMessage(output string, err error) string {
	if err != nil {
		output += "\n" + err.Error()
	}
	output = strings.TrimSpace(redact(output))
	const maxMessage = 4096
	output = strings.ToValidUTF8(output, "�")
	if len(output) > maxMessage {
		cut := maxMessage - len("…")
		for cut > 0 && !utf8.ValidString(output[:cut]) {
			cut--
		}
		output = output[:cut] + "…"
	}
	return output
}
