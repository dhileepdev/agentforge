package dashboard

import (
	"context"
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

func TestGuards(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	req := func(method, path, body, origin, host string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if auth {
			r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	h := s.host
	o := "http://" + h
	token := s.token
	if w := req("POST", "/login", "token="+token, o, h, false); w.Code != 204 {
		t.Fatal(w.Code)
	}
	for _, c := range []struct {
		method, path, body, origin, host string
		auth                             bool
		want                             int
	}{{"GET", "/api", "", "", h, false, 401}, {"GET", "/api", "", "", "evil.test", true, 403}, {"POST", "/login", "token=" + token, "https://evil.test", h, false, 403}, {"POST", "/login", "token=" + token, o, h, false, 403}, {"POST", "/action", "op=merge", o, h, true, 403}, {"POST", "/action", "csrf=" + s.csrf + "&op=arbitrary&id=" + strings.Repeat("a", 24), o, h, true, 400}, {"GET", "/detail?kind=agent.log&id=../x", "", "", h, true, 400}, {"GET", "/api", "", "", h, true, 200}, {"POST", "/action", url.Values{"csrf": {s.csrf}, "op": {"merge"}, "id": {strings.Repeat("a", 24)}}.Encode(), o, h, true, 400}, {"POST", "/action", url.Values{"csrf": {s.csrf}, "op": {"approve"}, "id": {strings.Repeat("a", 24)}, "confirm": {"yes"}}.Encode(), o, h, true, 400}} {
		if w := req(c.method, c.path, c.body, c.origin, c.host, c.auth); w.Code != c.want {
			t.Errorf("%s %s: %d want %d", c.method, c.path, w.Code, c.want)
		}
	}
	if w := req("GET", "/api", "", "", h, true); w.Code != 200 || !strings.Contains(w.Body.String(), `"operations":[]`) {
		t.Fatalf("snapshot missing operation journal: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestActionPassesReviewedRevisionAndCandidate(t *testing.T) {
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args")
	exe := filepath.Join(dir, "fake-agentforge")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argsPath + "'\n"
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:8765", dir, exe)
	s.issueLocked(httptest.NewRecorder())
	form := url.Values{
		"csrf":      {s.csrf},
		"op":        {"merge"},
		"id":        {strings.Repeat("a", 24)},
		"confirm":   {"yes"},
		"revision":  {strings.Repeat("b", 64)},
		"candidate": {strings.Repeat("c", 40)},
	}
	r := httptest.NewRequest("POST", "http://"+s.host+"/action", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("action status %d: %s", w.Code, w.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	var got []byte
	var err error
	for time.Now().Before(deadline) {
		got, err = os.ReadFile(argsPath)
		if err == nil && strings.Contains(string(got), "--yes\n") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil || !strings.Contains(string(got), "--yes\n") {
		t.Fatalf("command args were not completely recorded: args=%q err=%v", got, err)
	}
	for _, want := range []string{"run", "merge", "--revision", strings.Repeat("b", 64), "--candidate", strings.Repeat("c", 40), "--yes"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("command args missing %q: %s", want, got)
		}
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		operations, loadErr := s.loadOperations()
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		if len(operations) == 1 && operations[0].Status == "succeeded" {
			if operations[0].RunID != strings.Repeat("a", 24) || operations[0].Action != "merge" {
				t.Fatalf("wrong journal entry: %+v", operations[0])
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("operation completion was not durably journaled")
}

func TestActionPassesExplicitMeteredApproval(t *testing.T) {
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args")
	exe := filepath.Join(dir, "fake-agentforge")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+argsPath+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:8765", dir, exe)
	s.issueLocked(httptest.NewRecorder())
	form := url.Values{
		"csrf":          {s.csrf},
		"op":            {"approve"},
		"id":            {strings.Repeat("a", 24)},
		"confirm":       {"yes"},
		"revision":      {strings.Repeat("b", 64)},
		"allow-metered": {"yes"},
	}
	r := httptest.NewRequest("POST", "http://"+s.host+"/action", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("action status %d: %s", w.Code, w.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	var args []byte
	for time.Now().Before(deadline) {
		var err error
		args, err = os.ReadFile(argsPath)
		if err == nil && strings.Contains(string(args), "--yes\n") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(string(args), "--yes\n") {
		t.Fatalf("approval command did not finish recording arguments: %s", args)
	}
	for _, want := range []string{"run", "approve", "--revision", "--allow-metered", "--yes"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("command arguments missing %q: %s", want, args)
		}
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		operations, err := s.loadOperations()
		if err != nil {
			t.Fatal(err)
		}
		if len(operations) == 1 && operations[0].Status == "succeeded" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("metered approval action did not finish")
}

func TestActionRejectsMalformedMeteredApproval(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	s.issueLocked(httptest.NewRecorder())
	form := url.Values{"csrf": {s.csrf}, "op": {"approve"}, "id": {strings.Repeat("a", 24)}, "confirm": {"yes"}, "revision": {strings.Repeat("b", 64)}, "allow-metered": {"true"}}
	r := httptest.NewRequest("POST", "http://"+s.host+"/action", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "invalid metered approval") {
		t.Fatalf("malformed metered approval status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestStopOperationsCancelsAndJournalsActiveCommand(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake-agentforge")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nsleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := New("127.0.0.1:8765", dir, exe)
	s.operationContext, s.cancelOperations = ctx, cancel
	s.issueLocked(httptest.NewRecorder())
	form := url.Values{"csrf": {s.csrf}, "op": {"verify"}, "id": {strings.Repeat("a", 24)}, "confirm": {"yes"}}
	r := httptest.NewRequest("POST", "http://"+s.host+"/action", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("action status %d: %s", w.Code, w.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	var operations []Operation
	var err error
	for time.Now().Before(deadline) {
		operations, err = s.loadOperations()
		if err != nil {
			t.Fatal(err)
		}
		if len(operations) == 1 && operations[0].Status == "running" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(operations) != 1 || operations[0].Status != "running" {
		t.Fatalf("operation did not enter running state: %+v", operations)
	}
	done := make(chan struct{})
	go func() { s.stopOperations(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("operation did not stop after cancellation")
	}
	operations, err = s.loadOperations()
	if err != nil {
		t.Fatal(err)
	}
	if len(operations) != 1 || operations[0].Status != "failed" || operations[0].Finished == nil {
		t.Fatalf("cancelled operation was not finalized: %+v", operations)
	}
}

func TestActionRejectsConcurrentDashboardOperation(t *testing.T) {
	dir := t.TempDir()
	s := New("127.0.0.1:8765", dir, "/bin/false")
	s.issueLocked(httptest.NewRecorder())
	unlock, acquired, err := store.TryLock(filepath.Join(dir, "dashboard", "active.lock"))
	if err != nil || !acquired {
		t.Fatalf("active lock: acquired=%v err=%v", acquired, err)
	}
	defer unlock()
	form := url.Values{"csrf": {s.csrf}, "op": {"verify"}, "id": {strings.Repeat("a", 24)}, "confirm": {"yes"}}
	r := httptest.NewRequest("POST", "http://"+s.host+"/action", strings.NewReader(form.Encode()))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 409 {
		t.Fatalf("concurrent action status %d: %s", w.Code, w.Body.String())
	}
	operations, err := s.loadOperations()
	if err != nil || len(operations) != 0 {
		t.Fatalf("rejected action was journaled: operations=%+v err=%v", operations, err)
	}
}

func TestBoundedRedaction(t *testing.T) {
	p := filepath.Join(t.TempDir(), "log")
	os.WriteFile(p, []byte("token=secret-value\n"+strings.Repeat("x", 200000)), 0600)
	v, e := boundedFile(p)
	if e != nil || strings.Contains(v, "secret-value") || len(v) > 128<<10 {
		t.Fatal("bad redaction or bound")
	}
	link := p + "link"
	os.Symlink(p, link)
	if _, e = boundedFile(link); e == nil {
		t.Fatal("symlink accepted")
	}
}

func TestStreamLimitIndependentOfRequests(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	s.issueLocked(httptest.NewRecorder())
	for i := 0; i < cap(s.streams); i++ {
		s.streams <- struct{}{}
	}
	for _, tc := range []struct {
		path string
		want int
	}{{"/events", 429}, {"/api", 200}} {
		r := httptest.NewRequest("GET", "http://"+s.host+tc.path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d want %d", tc.path, w.Code, tc.want)
		}
	}
}

func TestSessionLifecycle(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	req := func(method, path, body, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+s.host+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", "http://"+s.host)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "af_session", Value: cookie})
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	token := s.token
	w := req("POST", "/login", "token="+token, "")
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	c := w.Result().Cookies()[0]
	old := c.Value
	csrf := s.csrf
	done := s.sessionDone
	if old == token || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe cookie")
	}
	if req("POST", "/login", "token="+token, "").Code != 403 {
		t.Fatal("bootstrap replay")
	}
	if req("POST", "/rotate", "csrf=bad", old).Code != 403 {
		t.Fatal("CSRF bypass")
	}
	w = req("POST", "/rotate", "csrf="+csrf, old)
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	next := w.Result().Cookies()[0].Value
	select {
	case <-done:
	default:
		t.Fatal("old stream not revoked")
	}
	if next == old || s.csrf == csrf || req("GET", "/api", "", old).Code != 401 {
		t.Fatal("rotation failed")
	}
	if req("POST", "/logout", "csrf="+csrf, next).Code != 403 {
		t.Fatal("old CSRF accepted")
	}
	w = req("POST", "/logout", "csrf="+s.csrf, next)
	if w.Code != 204 || w.Result().Cookies()[0].MaxAge >= 0 || req("GET", "/api", "", next).Code != 401 {
		t.Fatal("logout failed")
	}
}

func TestExpiredCredentials(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	s.bootstrapExpires = time.Now().Add(-time.Second)
	r := httptest.NewRequest("POST", "http://"+s.host+"/login", strings.NewReader("token="+s.token))
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("Origin", "http://"+s.host)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	s.issueLocked(httptest.NewRecorder())
	s.expires = time.Now().Add(-time.Second)
	r = httptest.NewRequest("GET", "http://"+s.host+"/api", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.AddCookie(&http.Cookie{Name: "af_session", Value: s.session})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
