package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func server(t *testing.T) *Server {
	t.Helper()
	s, e := New(Config{Practice: true, NoBrowser: true})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.listener.Close(); os.RemoveAll(s.sessionDir) })
	return s
}
func call(s *Server, path, body, host, origin string, cookie bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", s.URL()+strings.TrimPrefix(path, "/"), strings.NewReader(body))
	r.Host = host
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	if cookie {
		r.AddCookie(&http.Cookie{Name: s.cookie, Value: s.session})
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestSecurity(t *testing.T) {
	s := server(t)
	for _, path := range []string{"/api/pig-plan", "/api/save", "/api/review"} {
		for _, tc := range []struct {
			body, host, origin string
			cookie             bool
			code               int
		}{
			{`{"dangerous":true}`, s.host, "http://" + s.host, false, 401},
			{`{"dangerous":true}`, "evil.test", "http://" + s.host, true, 403},
			{`{"dangerous":true}`, s.host, "https://evil.test", true, 403},
			{`{"dangerous":"true"}`, s.host, "http://" + s.host, true, 400},
		} {
			if w := call(s, path, tc.body, tc.host, tc.origin, tc.cookie); w.Code != tc.code {
				t.Fatal("danger request security", path, w.Code, tc.code)
			}
		}
	}
	for _, x := range []struct {
		host, origin string
		cookie       bool
		want         int
	}{{s.host, "http://" + s.host, false, 401}, {"evil.test", "http://" + s.host, true, 403}, {s.host, "https://evil.test", true, 403}, {s.host, "", true, 403}, {s.host, "http://" + s.host, true, 200}} {
		w := call(s, "/api/info", "{}", x.host, x.origin, x.cookie)
		if w.Code != x.want {
			t.Fatal(w.Code, x.want)
		}
	}
	w := call(s, "/api/session", `{"token":"`+s.token+`"}`, s.host, "http://"+s.host, false)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe cookie")
	}
	w = call(s, "/api/info", `{} {}`, s.host, "http://"+s.host, true)
	if w.Code != 400 {
		t.Fatal("trailing data accepted")
	}
	w = call(s, "/api/info", `{"extra":1}`, s.host, "http://"+s.host, true)
	if w.Code != 400 {
		t.Fatal("unknown request property")
	}
	w = call(s, "/api/folder", `{"folder":"/"}`, s.host, "http://"+s.host, true)
	if w.Code != 409 {
		t.Fatal("demo folder escaped")
	}
}
func TestAssetsAndNoTokenLeak(t *testing.T) {
	s := server(t)
	for _, path := range []string{"/", "/app.js", "/style.css"} {
		r := httptest.NewRequest("GET", s.URL()+strings.TrimPrefix(path, "/"), nil)
		r.Host = s.host
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(s.token)) || w.Header().Get("Content-Security-Policy") == "" {
			t.Fatal("unsafe static response", path, w.Code)
		}
	}
}

// Exercises the live HTTP server lifecycle; windows-smoke.ps1 launches the Windows executable.
func TestLifecycle(t *testing.T) {
	s := server(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	client := &http.Client{Timeout: 5 * time.Second}
	r, e := client.Get(s.URL())
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, r.Body)
	r.Body.Close()
	cancel()
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(s.Launcher()); !os.IsNotExist(e) {
		t.Fatal("launch secret not cleaned")
	}
}
func TestHTTPFlow(t *testing.T) {
	s := server(t)
	request := func(action string, q any) []byte {
		t.Helper()
		b, _ := json.Marshal(q)
		w := call(s, "/api/"+action, string(b), s.host, "http://"+s.host, true)
		if w.Code != 200 {
			t.Fatal(action, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	var list []map[string]any
	json.Unmarshal(request("discover", map[string]any{}), &list)
	id := list[0]["id"].(string)
	var l map[string]any
	json.Unmarshal(request("load", map[string]any{"id": id}), &l)
	q := map[string]any{"id": id, "revision": l["revision"], "edits": map[string]string{"/moneyBig": `"3333"`}, "confirmed": true}
	request("review", q)
	request("save", q)
	var backups []map[string]any
	json.Unmarshal(request("backups", map[string]any{"id": id}), &backups)
	json.Unmarshal(request("load", map[string]any{"id": id}), &l)
	q = map[string]any{"id": id, "revision": l["revision"], "backup": backups[0]["id"], "confirmed": true}
	request("restore-preview", q)
	request("restore", q)
}
func TestFolderLock(t *testing.T) {
	folder := t.TempDir()
	s, e := New(Config{Folder: folder, NoBrowser: true, Backups: filepath.Join(t.TempDir(), "backups")})
	if e != nil {
		t.Fatal(e)
	}
	defer s.listener.Close()
	defer os.RemoveAll(s.sessionDir)
	w := call(s, "/api/folder", `{"folder":"."}`, s.host, "http://"+s.host, true)
	if w.Code != 409 {
		t.Fatal("folder lock ignored")
	}
}
