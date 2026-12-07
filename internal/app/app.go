package app

import (
	"billseditor/internal/save"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var assets embed.FS
var Version = "0.3.0-preview"
var Build = "development"

type Config struct {
	Folder, Backups     string
	Port                int
	NoBrowser, Practice bool
}
type Server struct {
	cfg                          Config
	store                        *save.Store
	token, session, cookie, host string
	mu                           sync.Mutex
	quit                         chan struct{}
	once                         sync.Once
	http                         *http.Server
	listener                     net.Listener
	sessionDir                   string
}
type request struct {
	Dangerous bool              `json:"dangerous"`
	Level     string            `json:"level"`
	ID        string            `json:"id"`
	Revision  string            `json:"revision"`
	Edits     map[string]string `json:"edits"`
	Confirmed bool              `json:"confirmed"`
	Backup    string            `json:"backup"`
	Folder    string            `json:"folder"`
	Token     string            `json:"token"`
	Action    string            `json:"action"`
	Node      string            `json:"node"`
}

func secret() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
func New(cfg Config) (*Server, error) {
	if cfg.Port < 0 || cfg.Port > 65535 {
		return nil, errors.New("port must be between 0 and 65535")
	}
	s := &Server{cfg: cfg, quit: make(chan struct{})}
	var err error
	s.token, err = secret()
	if err != nil {
		return nil, err
	}
	s.session, err = secret()
	if err != nil {
		return nil, err
	}
	s.cookie = "bills_" + s.token[:12]
	s.sessionDir, err = os.MkdirTemp("", "bills-editor-session-")
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(s.sessionDir)
		}
	}()
	folder := cfg.Folder
	if cfg.Practice {
		if folder != "" {
			return nil, errors.New("--demo cannot be combined with --folder")
		}
		folder = filepath.Join(s.sessionDir, "Fictional campaigns")
		if err = SeedPractice(folder); err != nil {
			return nil, err
		}
		cfg.Backups = filepath.Join(s.sessionDir, "Practice backups")
	}
	if folder == "" {
		folder = DefaultFolder()
	}
	if folder != "" {
		if p, e := save.Canonical(folder); e == nil {
			folder = p
		} else if cfg.Folder != "" {
			return nil, e
		}
	}
	if cfg.Backups == "" {
		base, e := os.UserCacheDir()
		if e != nil {
			return nil, e
		}
		cfg.Backups = filepath.Join(base, "BillsMustBePaidEditor", "Backups")
	}
	s.store = &save.Store{Folder: folder, Backups: cfg.Backups, Practice: cfg.Practice}
	s.listener, err = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", cfg.Port))
	if err != nil {
		return nil, err
	}
	s.host = s.listener.Addr().String()
	s.http = &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 180 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	launcher := `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><meta http-equiv="refresh" content="0;url=` + s.URL() + `#launch=` + s.token + `"><title>Open Bills editor</title><p>Opening the local editor…</p>`
	if err = os.WriteFile(s.Launcher(), []byte(launcher), 0600); err != nil {
		s.listener.Close()
		return nil, err
	}
	ok = true
	return s, nil
}
func (s *Server) URL() string      { return "http://" + s.host + "/" }
func (s *Server) Launcher() string { return filepath.Join(s.sessionDir, "Open editor.html") }
func (s *Server) Run(ctx context.Context) error {
	defer os.RemoveAll(s.sessionDir)
	errs := make(chan error, 1)
	go func() { errs <- s.http.Serve(s.listener) }()
	fmt.Println("Editor:", s.URL())
	fmt.Println("Launch shortcut:", s.Launcher())
	if !s.cfg.NoBrowser {
		if err := OpenBrowser(s.URL() + "#launch=" + s.token); err != nil {
			fmt.Println("Could not open your browser. Open the launch shortcut above to connect securely.")
		}
	}
	select {
	case <-ctx.Done():
	case <-s.quit:
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := s.http.Shutdown(shutdown)
	if err != nil {
		_ = s.http.Close()
	}
	return err
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; font-src 'none'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	origin := r.Header.Get("Origin")
	if r.Host != s.host || (origin != "" && origin != "http://"+s.host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		fail(w, 403, "This request did not come from the local editor.")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		if r.Method != "POST" {
			fail(w, 405, "Use POST.")
			return
		}
		if origin != "http://"+s.host {
			fail(w, 403, "A local Origin header is required.")
			return
		}
		if r.Header.Get("Content-Type") != "application/json" {
			fail(w, 415, "Use application/json.")
			return
		}
		var q request
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		d.DisallowUnknownFields()
		if err := d.Decode(&q); err != nil {
			fail(w, 400, "Invalid request body.")
			return
		}
		var extra any
		if d.Decode(&extra) != io.EOF {
			fail(w, 400, "Only one request object is allowed.")
			return
		}
		if r.URL.Path == "/api/session" {
			if subtle.ConstantTimeCompare([]byte(q.Token), []byte(s.token)) != 1 {
				fail(w, 403, "Open the launch shortcut from the editor window to connect.")
				return
			}
			http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			reply(w, map[string]bool{"ok": true})
			return
		}
		cookie, err := r.Cookie(s.cookie)
		if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.session)) != 1 {
			fail(w, 401, "Open the launch shortcut from the editor window to connect.")
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.api(w, r, q)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		fail(w, 405, "Use GET.")
		return
	}
	if r.URL.Path != "/" && r.URL.Path != "/app.js" && r.URL.Path != "/style.css" {
		http.NotFound(w, r)
		return
	}
	sub, _ := fs.Sub(assets, "web")
	http.FileServer(http.FS(sub)).ServeHTTP(w, r)
}
func (s *Server) api(w http.ResponseWriter, r *http.Request, q request) {
	var result any
	var err error
	switch r.URL.Path {
	case "/api/info":
		result = map[string]any{"version": Version, "build": Build, "practice": s.cfg.Practice, "folder": s.store.Folder, "backups": s.store.Backups, "folderLocked": s.cfg.Folder != "" || s.cfg.Practice, "gameWrites": true}
	case "/api/discover":
		if s.store.Folder == "" {
			result = []save.Candidate{}
		} else {
			result, err = save.Discover(s.store.Folder)
			if errors.Is(err, os.ErrNotExist) {
				result = []save.Candidate{}
				err = nil
			}
		}
	case "/api/folder":
		if s.cfg.Folder != "" || s.cfg.Practice {
			err = errors.New("this session is restricted to its launch folder; restart without --folder to choose another")
		} else {
			var folder string
			folder, err = save.Canonical(strings.Trim(strings.TrimSpace(q.Folder), `"`))
			if err == nil {
				s.store.Folder = folder
				result = map[string]string{"folder": folder}
			}
		}
	case "/api/pick-folder":
		if s.cfg.Folder != "" || s.cfg.Practice {
			err = errors.New("folder selection is locked for this session")
		} else {
			var folder string
			folder, err = PickFolder(r.Context())
			result = map[string]string{"folder": folder}
		}
	case "/api/load":
		result, err = s.store.Load(q.ID, q.Dangerous)
	case "/api/review":
		result, err = s.store.Review(q.ID, q.Revision, q.Edits, q.Dangerous)
	case "/api/upgrade-plan":
		result, err = s.store.PlanUpgrades(q.ID, q.Revision, q.Edits, q.Action, q.Node, q.Dangerous)
	case "/api/pig-plan":
		result, err = s.store.PlanPigs(q.ID, q.Revision, q.Edits, q.Action, q.Node, q.Level, q.Dangerous)
	case "/api/save":
		var id string
		id, err = s.store.Write(q.ID, q.Revision, q.Edits, q.Confirmed, q.Dangerous)
		result = map[string]string{"backup": id}
	case "/api/backups":
		result, err = s.store.BackupsFor(q.ID)
	case "/api/restore-preview":
		result, err = s.store.RestorePreview(q.ID, q.Backup, q.Revision)
	case "/api/restore":
		var id string
		id, err = s.store.Restore(q.ID, q.Backup, q.Revision, q.Confirmed)
		result = map[string]string{"backup": id}
	case "/api/quit":
		result = map[string]bool{"ok": true}
		s.once.Do(func() { close(s.quit) })
	default:
		fail(w, 404, "Unknown action.")
		return
	}
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	reply(w, result)
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
func SeedPractice(folder string) error {
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	for _, x := range []struct{ name, balance string }{{"save.json", "1250"}, {"save2.json", "820"}} {
		b := save.SyntheticGame(x.balance)
		if err := os.WriteFile(filepath.Join(folder, x.name), []byte(b), 0600); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(folder, x.name+".bak"), []byte(b), 0600); err != nil {
			return err
		}
	}
	return nil
}
