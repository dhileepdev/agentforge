package dashboard

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/internal/store"
)

func TestOperationJournalRecoversInterruptedWorkWithoutRetry(t *testing.T) {
	config := t.TempDir()
	s := New("127.0.0.1:8765", config, "/bin/false")
	interrupted := Operation{Schema: 1, ID: strings.Repeat("a", 64), RunID: strings.Repeat("b", 24), Action: "verify", Status: "running", Started: time.Now().Add(-time.Minute)}
	active := Operation{Schema: 1, ID: strings.Repeat("c", 64), RunID: strings.Repeat("d", 24), Action: "start", Status: "running", Started: time.Now()}
	if err := s.saveOperation(interrupted); err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(s.operationRoot())
	if err != nil || dirInfo.Mode().Perm() != 0700 {
		t.Fatalf("journal directory permissions: info=%v err=%v", dirInfo, err)
	}
	fileInfo, err := os.Stat(filepath.Join(s.operationRoot(), interrupted.ID+".json"))
	if err != nil || fileInfo.Mode().Perm() != 0600 {
		t.Fatalf("journal record permissions: info=%v err=%v", fileInfo, err)
	}
	if err := s.saveOperation(active); err != nil {
		t.Fatal(err)
	}
	activeUnlock, acquired, err := store.TryLock(filepath.Join(s.operationRoot(), active.ID+".lock"))
	if err != nil || !acquired {
		t.Fatalf("active operation lock: acquired=%v err=%v", acquired, err)
	}
	restarted := New("127.0.0.1:8766", config, "/bin/false")
	operations, err := restarted.loadOperations()
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, op := range operations {
		statuses[op.ID] = op.Status
	}
	if statuses[interrupted.ID] != "interrupted" {
		t.Fatalf("dead operation status = %q", statuses[interrupted.ID])
	}
	if statuses[active.ID] != "running" {
		t.Fatalf("live operation was recovered: %q", statuses[active.ID])
	}
	activeUnlock()
	restarted = New("127.0.0.1:8767", config, "/bin/false")
	operations, err = restarted.loadOperations()
	if err != nil {
		t.Fatal(err)
	}
	statuses = map[string]string{}
	for _, op := range operations {
		statuses[op.ID] = op.Status
	}
	if statuses[active.ID] != "interrupted" {
		t.Fatalf("released operation status = %q", statuses[active.ID])
	}
}

func TestOperationJournalRejectsCorruptAndOversizedRecords(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	id := strings.Repeat("e", 64)
	p := filepath.Join(s.operationRoot(), id+".json")
	if err := os.WriteFile(p, []byte("not json"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadOperations(); err == nil {
		t.Fatal("corrupt journal accepted")
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", operationRecordLimit+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadOperations(); err == nil || !strings.Contains(err.Error(), "exceeds size limit") {
		t.Fatalf("oversized journal error = %v", err)
	}
}

func TestCorruptJournalBlocksNewActions(t *testing.T) {
	config := t.TempDir()
	id := strings.Repeat("f", 64)
	root := filepath.Join(config, "dashboard", "operations")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, id+".json"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:8765", config, "/bin/false")
	s.issueLocked(httptest.NewRecorder())
	form := url.Values{"csrf": {s.csrf}, "op": {"verify"}, "id": {strings.Repeat("a", 24)}, "confirm": {"yes"}}
	r := httptest.NewRequest("POST", "http://"+s.host+"/action", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatalf("corrupt journal action status %d: %s", w.Code, w.Body.String())
	}
}

func TestOperationMessageIsRedactedAndBounded(t *testing.T) {
	message := operationMessage("token=top-secret\n"+strings.Repeat("x", 5000), nil)
	if strings.Contains(message, "top-secret") || len(message) > 4097 {
		t.Fatalf("unsafe operation message: length=%d", len(message))
	}
}
