package dashboard

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuards(t *testing.T) {
	s := New("127.0.0.1:8765", t.TempDir(), "/bin/false")
	req := func(method, path, body, origin, host string, auth bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if auth {
			r.AddCookie(&http.Cookie{Name: "af_session", Value: s.token})
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	h := s.host
	o := "http://" + h
	for _, c := range []struct {
		method, path, body, origin, host string
		auth                             bool
		want                             int
	}{{"GET", "/api", "", "", h, false, 401}, {"GET", "/api", "", "", "evil.test", true, 403}, {"POST", "/login", "token=" + s.token, "https://evil.test", h, false, 403}, {"POST", "/login", "token=" + s.token, o, h, false, 204}, {"POST", "/action", "op=merge", o, h, true, 403}, {"POST", "/action", "csrf=" + s.csrf + "&op=arbitrary&id=" + strings.Repeat("a", 24), o, h, true, 400}, {"GET", "/detail?kind=agent.log&id=../x", "", "", h, true, 400}, {"GET", "/api", "", "", h, true, 200}, {"POST", "/action", url.Values{"csrf": {s.csrf}, "op": {"merge"}, "id": {strings.Repeat("a", 24)}}.Encode(), o, h, true, 400}} {
		if w := req(c.method, c.path, c.body, c.origin, c.host, c.auth); w.Code != c.want {
			t.Errorf("%s %s: %d want %d", c.method, c.path, w.Code, c.want)
		}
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
	for i := 0; i < cap(s.streams); i++ {
		s.streams <- struct{}{}
	}
	for _, tc := range []struct {
		path string
		want int
	}{{"/events", 429}, {"/api", 200}} {
		r := httptest.NewRequest("GET", "http://"+s.host+tc.path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		r.AddCookie(&http.Cookie{Name: "af_session", Value: s.token})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d want %d", tc.path, w.Code, tc.want)
		}
	}
}
