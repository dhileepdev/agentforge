// Package dashboard serves a supervised, loopback-only control center.
package dashboard

import (
	"agentforge/internal/engine"
	"agentforge/internal/orchestrator"
	"agentforge/internal/process"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"agentforge/internal/store"
)

//go:embed index.html app.js style.css brand-mark.svg
var assets embed.FS
var idRE = regexp.MustCompile(`^[a-f0-9]{24}$`)
var revisionRE = regexp.MustCompile(`^[a-f0-9]{64}$`)
var candidateRE = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)
var secrets = regexp.MustCompile(`(?i)(bearer\s+\S+|(?:api[_-]?key|token|password|secret|authorization)\s*[:=]\s*[^\s]+)`)

type Project struct {
	Path      string `json:"path"`
	Blueprint string `json:"blueprint"`
}
type ProjectView struct {
	Name, Path, Blueprint, Branch, Commit, Changes, Error string
	Tasks                                                 []engine.BoardTask
}
type RunView struct {
	orchestrator.Run
	Integrity string
	Revision  string
}
type Server struct {
	host, token, csrf, config, executable string
	session                               string
	sessionDone                           chan struct{}
	sessionMu                             sync.Mutex
	bootstrapExpires                      time.Time
	expires                               time.Time
	mu                                    sync.Mutex
	busy                                  bool
	result                                string
	journalError                          string
	revision                              uint64
	slots                                 chan struct{}
	streams                               chan struct{}
	operationContext                      context.Context
	cancelOperations                      context.CancelFunc
	stopping                              bool
	operationsWG                          sync.WaitGroup
	journalMu                             sync.Mutex
}

func random() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func New(host, config, exe string) *Server {
	s := &Server{host: host, token: random(), config: config, executable: exe, bootstrapExpires: time.Now().Add(15 * time.Minute), slots: make(chan struct{}, 8), streams: make(chan struct{}, 2), operationContext: context.Background()}
	if err := s.recoverOperations(); err != nil {
		s.journalError = err.Error()
	}
	return s
}
func (s *Server) URL() string {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	return "http://" + s.host + "/#" + s.token
}
func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (s *Server) projects() (map[string]Project, error) {
	m := map[string]Project{}
	b, e := os.ReadFile(filepath.Join(s.config, "projects.json"))
	if os.IsNotExist(e) {
		return m, nil
	}
	if e != nil {
		return nil, e
	}
	e = json.Unmarshal(b, &m)
	return m, e
}
func (s *Server) root() string { return filepath.Join(s.config, "runs") }

type sessionContext struct {
	id, csrf string
	done     <-chan struct{}
	expires  time.Time
}
type sessionKey struct{}

func (s *Server) auth(r *http.Request) (sessionContext, bool) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	c, e := r.Cookie("af_session")
	return sessionContext{s.session, s.csrf, s.sessionDone, s.expires}, e == nil && s.session != "" && time.Now().Before(s.expires) && equal(c.Value, s.session)
}
func (s *Server) revokeLocked() {
	if s.sessionDone != nil {
		close(s.sessionDone)
	}
	s.sessionDone = nil
	s.session = ""
	s.csrf = ""
}
func (s *Server) issueLocked(w http.ResponseWriter) {
	s.revokeLocked()
	s.session = random()
	s.csrf = random()
	s.sessionDone = make(chan struct{})
	s.expires = time.Now().Add(8 * time.Hour)
	http.SetCookie(w, &http.Cookie{Name: "af_session", Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 28800})
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil || net.ParseIP(ip) == nil || !net.ParseIP(ip).IsLoopback() || r.Host != s.host {
		http.Error(w, "forbidden host", 403)
		return
	}
	if r.Method != "GET" && r.Method != "POST" {
		http.Error(w, "method", 405)
		return
	}
	if r.Method == "POST" {
		if r.Header.Get("Origin") != "http://"+s.host {
			http.Error(w, "origin", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32768)
		if e := r.ParseForm(); e != nil {
			http.Error(w, "invalid form", 400)
			return
		}
	}
	if r.URL.Path == "/login" && r.Method == "POST" {
		s.sessionMu.Lock()
		defer s.sessionMu.Unlock()
		if s.token == "" || !equal(r.PostForm.Get("token"), s.token) || !time.Now().Before(s.bootstrapExpires) {
			http.Error(w, "invalid session", 403)
			return
		}
		s.token = ""
		s.issueLocked(w)
		w.WriteHeader(204)
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/app.js" || r.URL.Path == "/style.css" || r.URL.Path == "/brand-mark.svg") {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		b, _ := assets.ReadFile(name)
		ct := map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "style.css": "text/css; charset=utf-8", "brand-mark.svg": "image/svg+xml; charset=utf-8"}
		w.Header().Set("Content-Type", ct[name])
		if name == "index.html" {
			t, e := template.New("index").Parse(string(b))
			if e != nil {
				http.Error(w, "template", 500)
				return
			}
			t.Execute(w, nil)
		} else {
			w.Write(b)
		}
		return
	}
	session, ok := s.auth(r)
	if !ok {
		http.Error(w, "session required", 401)
		return
	}
	if r.Method == "POST" && !equal(r.PostForm.Get("csrf"), session.csrf) {
		http.Error(w, "csrf", 403)
		return
	}
	if r.Method == "POST" && (r.URL.Path == "/logout" || r.URL.Path == "/rotate") {
		s.sessionMu.Lock()
		defer s.sessionMu.Unlock()
		if !equal(session.id, s.session) || !time.Now().Before(s.expires) {
			http.Error(w, "session required", 401)
			return
		}
		if r.URL.Path == "/rotate" {
			s.issueLocked(w)
		} else {
			s.revokeLocked()
			http.SetCookie(w, &http.Cookie{Name: "af_session", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		}
		w.WriteHeader(204)
		return
	}
	r = r.WithContext(context.WithValue(r.Context(), sessionKey{}, session))
	if r.URL.Path == "/events" && r.Method == "GET" {
		s.events(w, r)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		http.Error(w, "busy", 429)
		return
	}
	switch {
	case r.URL.Path == "/api" && r.Method == "GET":
		s.snapshot(w, r)
	case r.URL.Path == "/detail" && r.Method == "GET":
		s.detail(w, r)
	case r.URL.Path == "/action" && r.Method == "POST":
		s.action(w, r)
	default:
		http.NotFound(w, r)
	}
}
func git(ctx context.Context, p string, args ...string) string {
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	b, e := exec.CommandContext(c, "git", append([]string{"-C", p}, args...)...).Output()
	if e != nil {
		return "unavailable"
	}
	return string(b)
}
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	if err := s.recoverOperations(); err != nil {
		http.Error(w, "operation journal unavailable", 500)
		return
	}
	operations, e := s.loadOperations()
	if e != nil {
		http.Error(w, "operation journal unavailable", 500)
		return
	}
	m, e := s.projects()
	if e != nil {
		http.Error(w, "registry unavailable", 500)
		return
	}
	ps := []ProjectView{}
	for n, p := range m {
		v := ProjectView{Name: n, Path: p.Path, Blueprint: p.Blueprint, Branch: git(r.Context(), p.Path, "branch", "--show-current"), Commit: git(r.Context(), p.Path, "rev-parse", "--short", "HEAD"), Changes: git(r.Context(), p.Path, "status", "--short")}
		v.Tasks, e = engine.Board(p.Path)
		if e != nil {
			v.Error = e.Error()
		}
		ps = append(ps, v)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Name < ps[j].Name })
	rs := []RunView{}
	entries, _ := os.ReadDir(s.root())
	for _, d := range entries {
		if !idRE.MatchString(d.Name()) {
			continue
		}
		v, e := orchestrator.Show(s.root(), d.Name())
		if e == nil {
			rs = append(rs, RunView{Run: v, Integrity: orchestrator.EvidenceStatus(s.root(), v.ID), Revision: orchestrator.RevisionFingerprint(v)})
		}
	}
	caps := map[string]bool{}
	for _, n := range []string{"codex", "claude", "gemini", "docker"} {
		_, e := exec.LookPath(n)
		caps[n] = e == nil
	}
	s.mu.Lock()
	busy, result := s.busy, s.result
	s.mu.Unlock()
	for _, operation := range operations {
		if operation.Status == "running" {
			busy = true
			break
		}
	}
	if len(operations) > 100 {
		operations = operations[:100]
	}
	if result == "" && len(operations) > 0 {
		result = operations[0].Message
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"projects": ps, "runs": rs, "operations": operations, "capabilities": caps, "csrf": r.Context().Value(sessionKey{}).(sessionContext).csrf, "busy": busy, "result": result})
}
func redact(v string) string {
	v = secrets.ReplaceAllString(v, "[REDACTED]")
	for _, x := range os.Environ() {
		k, val, ok := strings.Cut(x, "=")
		if ok && len(val) >= 4 && regexp.MustCompile(`(?i)(token|secret|password|key)`).MatchString(k) {
			v = strings.ReplaceAll(v, val, "[REDACTED]")
		}
	}
	return v
}
func boundedFile(p string) (string, error) {
	st, e := os.Lstat(p)
	if e != nil {
		return "", e
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("not regular")
	}
	f, e := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return "", e
	}
	defer f.Close()
	st, e = f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("not regular")
	}
	b, e := io.ReadAll(io.LimitReader(f, 128<<10))
	return redact(string(b)), e
}
func (s *Server) detail(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	q := r.URL.Query()
	id, kind := q.Get("id"), q.Get("kind")
	var out string
	var e error
	if kind == "skills" {
		m, x := s.projects()
		p, ok := m[q.Get("project")]
		if x != nil || !ok {
			http.Error(w, "unknown project", 400)
			return
		}
		out, e = s.command(ctx, "skills", "diff", "--project", p.Path)
	} else {
		if !idRE.MatchString(id) {
			http.Error(w, "invalid id", 400)
			return
		}
		if _, e = orchestrator.Show(s.root(), id); e != nil {
			http.NotFound(w, r)
			return
		}
		switch kind {
		case "agent.log", "verify.log":
			out, e = boundedFile(filepath.Join(s.root(), id, kind))
		case "review":
			out, e = s.command(ctx, "run", "review", "--id", id)
		default:
			http.Error(w, "invalid detail", 400)
			return
		}
	}
	if e != nil {
		http.Error(w, "detail unavailable: "+redact(e.Error()), 400)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, out)
}

type limitWriter struct{ b strings.Builder }

func (l *limitWriter) Write(p []byte) (int, error) {
	n := len(p)
	left := (128 << 10) - l.b.Len()
	if left > 0 {
		if len(p) > left {
			p = p[:left]
		}
		l.b.Write(p)
	}
	return n, nil
}
func (s *Server) command(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3700*time.Second)
	defer cancel()
	c := process.Command(ctx, s.executable, args...)
	c.Env = append(os.Environ(), "AGENTFORGE_CONFIG_DIR="+s.config)
	var l limitWriter
	c.Stdout = &l
	c.Stderr = &l
	e := c.Run()
	return redact(l.b.String()), e
}
func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	op, id := f.Get("op"), f.Get("id")
	var args []string
	if op == "plan" {
		m, e := s.projects()
		p, ok := m[f.Get("project")]
		if e != nil || !ok || len(f.Get("prompt")) > 8000 || f.Get("task") == "" {
			http.Error(w, "invalid plan", 400)
			return
		}
		provider := f.Get("provider")
		if provider != "manual" && provider != "codex" && provider != "claude" && provider != "gemini" {
			http.Error(w, "provider", 400)
			return
		}
		args = []string{"run", "plan", "--project", p.Path, "--task", f.Get("task"), "--provider", provider, "--prompt", f.Get("prompt"), "--role", f.Get("role"), "--timeout", f.Get("timeout")}
	} else {
		if !idRE.MatchString(id) {
			http.Error(w, "invalid id", 400)
			return
		}
		switch op {
		case "approve", "merge", "cleanup", "abandon", "start", "submit", "verify", "cancel", "recover":
		default:
			http.Error(w, "invalid operation", 400)
			return
		}
		if f.Get("confirm") != "yes" {
			http.Error(w, "explicit confirmation required", 400)
			return
		}
		if op == "approve" || op == "start" || op == "merge" {
			if !revisionRE.MatchString(f.Get("revision")) {
				http.Error(w, "current run revision required; refresh and review again", 400)
				return
			}
			args = append(args, "--revision", f.Get("revision"))
		}
		if op == "approve" {
			metered := f.Get("allow-metered")
			if metered != "" && metered != "yes" {
				http.Error(w, "invalid metered approval", 400)
				return
			}
			if metered == "yes" {
				args = append(args, "--allow-metered")
			}
		}
		if op == "merge" {
			if !candidateRE.MatchString(f.Get("candidate")) {
				http.Error(w, "verified candidate commit required", 400)
				return
			}
			args = append(args, "--candidate", f.Get("candidate"))
		}
		args = append([]string{"run", op, "--id", id}, args...)
		if op == "approve" || op == "merge" || op == "cleanup" || op == "abandon" {
			args = append(args, "--yes")
		}
	}
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	session := r.Context().Value(sessionKey{}).(sessionContext)
	if !equal(session.id, s.session) || !time.Now().Before(s.expires) {
		http.Error(w, "session required", 401)
		return
	}
	if err := s.recoverOperations(); err != nil {
		s.mu.Lock()
		s.journalError = err.Error()
		s.mu.Unlock()
		http.Error(w, "operation journal unavailable", 503)
		return
	}
	s.mu.Lock()
	journalError := s.journalError
	s.mu.Unlock()
	if journalError != "" {
		http.Error(w, "operation journal unavailable", 503)
		return
	}
	var activeUnlock func()
	if op != "cancel" {
		var acquired bool
		var err error
		activeUnlock, acquired, err = store.TryLock(filepath.Join(s.config, "dashboard", "active.lock"))
		if err != nil {
			http.Error(w, "operation lock unavailable", 503)
			return
		}
		if !acquired {
			http.Error(w, "operation already running", 409)
			return
		}
	}
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		if activeUnlock != nil {
			activeUnlock()
		}
		http.Error(w, "dashboard is stopping", 503)
		return
	}
	if s.journalError != "" {
		s.mu.Unlock()
		if activeUnlock != nil {
			activeUnlock()
		}
		http.Error(w, "operation journal unavailable", 503)
		return
	}
	if s.busy && op != "cancel" {
		s.mu.Unlock()
		if activeUnlock != nil {
			activeUnlock()
		}
		http.Error(w, "operation already running", 409)
		return
	}
	if op != "cancel" {
		s.busy = true
	}
	s.operationsWG.Add(1)
	s.mu.Unlock()
	record := Operation{Schema: 1, ID: random(), RunID: id, Action: op, Status: "running", Started: time.Now().UTC()}
	opUnlock, acquired, err := store.TryLock(filepath.Join(s.operationRoot(), record.ID+".lock"))
	if err != nil || !acquired {
		if activeUnlock != nil {
			activeUnlock()
		}
		s.mu.Lock()
		if op != "cancel" {
			s.busy = false
		}
		s.mu.Unlock()
		s.operationsWG.Done()
		http.Error(w, "operation journal lock unavailable", 503)
		return
	}
	if err = s.saveOperation(record); err != nil {
		opUnlock()
		if activeUnlock != nil {
			activeUnlock()
		}
		s.mu.Lock()
		if op != "cancel" {
			s.busy = false
		}
		s.mu.Unlock()
		s.operationsWG.Done()
		http.Error(w, "operation journal write failed", 503)
		return
	}
	go func() {
		defer s.operationsWG.Done()
		out, e := s.command(s.operationContext, args...)
		record.Status = "succeeded"
		if e != nil {
			record.Status = "failed"
		}
		if op == "plan" && idRE.MatchString(strings.TrimSpace(out)) {
			record.RunID = strings.TrimSpace(out)
		}
		record.Message = operationMessage(out, e)
		finished := time.Now().UTC()
		record.Finished = &finished
		journalErr := s.saveOperation(record)
		opUnlock()
		if activeUnlock != nil {
			activeUnlock()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.result = record.Message
		if journalErr != nil {
			s.journalError = journalErr.Error()
			s.result = "Operation finished but its journal result could not be saved. Restart and inspect run state before retrying."
		}
		if op != "cancel" {
			s.busy = false
		}
		s.revision++
	}()
	w.WriteHeader(202)
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	_, ok := w.(http.Flusher)
	if !ok {
		return
	}
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		http.Error(w, "busy", 429)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		if s.operationContext != nil {
			select {
			case <-s.operationContext.Done():
				return
			default:
			}
		}
		session := r.Context().Value(sessionKey{}).(sessionContext)
		select {
		case <-session.done:
			return
		default:
		}
		if !time.Now().Before(session.expires) {
			return
		}
		controller := http.NewResponseController(w)
		if err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return
		}
		if _, err := fmt.Fprint(w, "event: refresh\ndata: {}\n\n"); err != nil {
			return
		}
		if err := controller.Flush(); err != nil {
			return
		}
		select {
		case <-session.done:
			return
		case <-s.operationContext.Done():
			return
		case <-r.Context().Done():
			return
		case <-t.C:
		}
	}
}
func Serve(port string, config, exe string) error {
	l, e := net.Listen("tcp4", "127.0.0.1:"+port)
	if e != nil {
		return e
	}
	s := New(l.Addr().String(), config, exe)
	opCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.operationContext = opCtx
	s.cancelOperations = cancel
	s.mu.Unlock()
	fmt.Println("Open locally:", s.URL())
	httpServer := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	serveResult := make(chan error, 1)
	go func() { serveResult <- httpServer.Serve(l) }()
	signalContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	select {
	case err := <-serveResult:
		if err != http.ErrServerClosed {
			httpServer.Close()
		}
		s.stopOperations()
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-signalContext.Done():
		s.stopOperations()
		shutdownContext, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := httpServer.Shutdown(shutdownContext)
		shutdownCancel()
		if err != nil {
			httpServer.Close()
		}
		return err
	}
}

func (s *Server) stopOperations() {
	s.mu.Lock()
	s.stopping = true
	cancel := s.cancelOperations
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.operationsWG.Wait()
}
