package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"portfolio-api/internal/api"
	"portfolio-api/internal/config"
	"portfolio-api/internal/docs"
	"portfolio-api/internal/model"
	"portfolio-api/internal/store"
)

const adminPassword = "correct-horse-battery"

type recorder struct{ got []model.Connection }

func (r *recorder) NewConnection(c model.Connection) { r.got = append(r.got, c) }

type env struct {
	t     *testing.T
	srv   *api.Server
	h     http.Handler
	note  *recorder
	cvDir string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	note := &recorder{}
	cvDir := filepath.Join(t.TempDir(), "cv")
	srv, err := api.New(api.Options{
		Config: config.Config{
			Env: "development", AdminPassword: adminPassword,
			TokenSecret: []byte("0123456789abcdef0123456789abcdef"), TokenTTL: 3600e9,
			CVDir: cvDir, CVMaxBytes: 64 << 10,
		},
		Store: st, Notifier: note,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, srv: srv, h: srv.Handler(), note: note, cvDir: cvDir}
}

type resp struct {
	*httptest.ResponseRecorder
}

func (e *env) do(method, path, token string, body any) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			rd = strings.NewReader(s)
		} else {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = "203.0.113.7:4444"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{rec}
}

func (r resp) json(v any) {
	if err := json.Unmarshal(r.Body.Bytes(), v); err != nil {
		panic("bad json: " + r.Body.String())
	}
}

func (r resp) errCode() string {
	var b struct {
		Error struct {
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	r.json(&b)
	return b.Error.Code
}

func (e *env) login() string {
	e.t.Helper()
	r := e.do("POST", "/api/v1/auth/login", "", map[string]string{"password": adminPassword})
	if r.Code != 200 {
		e.t.Fatalf("login: %d %s", r.Code, r.Body)
	}
	var b struct{ Token string }
	r.json(&b)
	return b.Token
}

func want(t *testing.T, r resp, code int, errCode string) {
	t.Helper()
	if r.Code != code {
		t.Fatalf("status = %d, want %d; body: %s", r.Code, code, r.Body)
	}
	if errCode != "" && r.errCode() != errCode {
		t.Fatalf("error code = %q, want %q; body: %s", r.errCode(), errCode, r.Body)
	}
}

var validProject = map[string]any{
	"name": "Demo App", "role": "Developer", "status": "deployed",
	"architecture": []string{"Go", "go", "SQLite"}, "license": "MIT",
	"is_public": true, "code_url": "https://github.com/me/demo",
}

func TestAuthRequiredForWrites(t *testing.T) {
	e := newEnv(t)
	want(t, e.do("POST", "/api/v1/projects", "", validProject), 401, "unauthorized")
	want(t, e.do("POST", "/api/v1/projects", "garbage", validProject), 401, "unauthorized")
	want(t, e.do("GET", "/api/v1/connections", "", nil), 401, "unauthorized")
	want(t, e.do("PUT", "/api/v1/profile", "", map[string]string{"name": "x"}), 401, "unauthorized")
	want(t, e.do("GET", "/api/v1/stats", "", nil), 401, "unauthorized")
	// A stale/bad token on an optional-auth route must not silently downgrade to anonymous.
	want(t, e.do("GET", "/api/v1/projects", "garbage", nil), 401, "unauthorized")
	want(t, e.do("POST", "/api/v1/auth/login", "", map[string]string{"password": "wrong"}), 401, "invalid_credentials")
}

func TestProjectLifecycle(t *testing.T) {
	e := newEnv(t)
	tok := e.login()

	r := e.do("POST", "/api/v1/projects", tok, validProject)
	want(t, r, 201, "")
	if loc := r.Header().Get("Location"); loc != "/api/v1/projects/demo-app" {
		t.Fatalf("Location = %q", loc)
	}
	var p model.Project
	r.json(&p)
	if p.Slug != "demo-app" || len(p.Architecture) != 2 || !p.Visible {
		t.Fatalf("unexpected project: %+v", p)
	}

	want(t, e.do("POST", "/api/v1/projects", tok, validProject), 409, "conflict")

	// Validation: all problems are reported together.
	r = e.do("POST", "/api/v1/projects", tok, map[string]any{
		"name": "", "role": "x", "status": "nope", "is_public": true, "code_url": "javascript:alert(1)",
	})
	want(t, r, 422, "validation_failed")
	for _, f := range []string{`"name"`, `"status"`, `"code_url"`} {
		if !strings.Contains(r.Body.String(), f) {
			t.Errorf("expected a detail for %s in %s", f, r.Body)
		}
	}
	// is_public requires a code link.
	want(t, e.do("POST", "/api/v1/projects", tok, map[string]any{
		"name": "Open", "role": "r", "status": "beta", "is_public": true}), 422, "validation_failed")

	// Unknown fields and wrong types are rejected cleanly.
	want(t, e.do("POST", "/api/v1/projects", tok, `{"name":"a","bogus":1}`), 422, "validation_failed")
	want(t, e.do("POST", "/api/v1/projects", tok, `{"name":`), 400, "bad_request")
	want(t, e.do("POST", "/api/v1/projects", tok, `{"name":5}`), 422, "validation_failed")

	// PATCH changes only what is sent.
	r = e.do("PATCH", "/api/v1/projects/demo-app", tok, map[string]any{"status": "maintenance", "featured": true})
	want(t, r, 200, "")
	r.json(&p)
	if p.Status != model.StatusMaintenance || !p.Featured || p.Role != "Developer" {
		t.Fatalf("patch result: %+v", p)
	}

	// PUT can rename the slug.
	put := map[string]any{}
	for k, v := range validProject {
		put[k] = v
	}
	put["slug"], put["name"] = "renamed", "Renamed"
	want(t, e.do("PUT", "/api/v1/projects/demo-app", tok, put), 200, "")
	want(t, e.do("GET", "/api/v1/projects/demo-app", "", nil), 404, "not_found")
	want(t, e.do("GET", "/api/v1/projects/renamed", "", nil), 200, "")

	// Filters + envelope.
	r = e.do("GET", "/api/v1/projects?tech=sqlite&status=deployed", "", nil)
	want(t, r, 200, "")
	var list struct {
		Data []model.Project
		Meta struct{ Total, Limit, Offset int }
	}
	r.json(&list)
	if list.Meta.Total != 1 || len(list.Data) != 1 || list.Meta.Limit != 50 {
		t.Fatalf("list: %s", r.Body)
	}
	want(t, e.do("GET", "/api/v1/projects?status=bogus", "", nil), 422, "validation_failed")
	want(t, e.do("GET", "/api/v1/projects?limit=1000", "", nil), 422, "validation_failed")

	want(t, e.do("DELETE", "/api/v1/projects/renamed", tok, nil), 204, "")
	want(t, e.do("DELETE", "/api/v1/projects/renamed", tok, nil), 404, "not_found")
}

func TestDraftsAreAdminOnly(t *testing.T) {
	e := newEnv(t)
	tok := e.login()
	draft := map[string]any{"name": "Draft", "role": "r", "status": "planned", "visible": false}
	want(t, e.do("POST", "/api/v1/projects", tok, draft), 201, "")

	want(t, e.do("GET", "/api/v1/projects/draft", "", nil), 404, "not_found")
	want(t, e.do("GET", "/api/v1/projects/draft/badge.svg", "", nil), 404, "not_found")
	want(t, e.do("GET", "/api/v1/projects/draft", tok, nil), 200, "")

	count := func(token string) int {
		var l struct{ Meta struct{ Total int } }
		e.do("GET", "/api/v1/projects", token, nil).json(&l)
		return l.Meta.Total
	}
	if count("") != 0 || count(tok) != 1 {
		t.Fatalf("public=%d admin=%d", count(""), count(tok))
	}
}

func TestContactForm(t *testing.T) {
	e := newEnv(t)
	tok := e.login()
	msg := map[string]any{"name": "Ada", "email": "ada@example.com", "message": "Hello there, lovely portfolio!"}

	r := e.do("POST", "/api/v1/connections", "", msg)
	want(t, r, 201, "")
	var receipt struct{ ID int64 }
	r.json(&receipt)
	if receipt.ID == 0 || len(e.note.got) != 1 {
		t.Fatalf("receipt=%+v notified=%d", receipt, len(e.note.got))
	}

	// Honeypot: looks successful, stores and notifies nothing.
	bot := map[string]any{"name": "Bot", "email": "bot@example.com", "message": "buy cheap pills now!!", "website": "http://spam"}
	r = e.do("POST", "/api/v1/connections", "", bot)
	want(t, r, 201, "")
	if len(e.note.got) != 1 {
		t.Fatal("honeypot submission must not notify")
	}

	// Validation.
	want(t, e.do("POST", "/api/v1/connections", "", map[string]any{
		"name": "A", "email": "not-an-email", "message": "short"}), 422, "validation_failed")

	// Fourth request in the burst is rate limited.
	r = e.do("POST", "/api/v1/connections", "", msg)
	want(t, r, 429, "rate_limited")
	if r.Header().Get("Retry-After") == "" {
		t.Error("missing Retry-After")
	}

	// Admin side.
	var list struct {
		Data []model.Connection
		Meta struct{ Total int }
	}
	e.do("GET", "/api/v1/connections", tok, nil).json(&list)
	if list.Meta.Total != 1 || list.Data[0].Status != model.ConnNew || list.Data[0].IPHash == "" ||
		strings.Contains(list.Data[0].IPHash, "203.0.113.7") {
		t.Fatalf("admin list: %+v", list)
	}
	want(t, e.do("PATCH", "/api/v1/connections/1", tok, map[string]string{"status": "replied"}), 200, "")
	want(t, e.do("PATCH", "/api/v1/connections/1", tok, map[string]string{"status": "bad"}), 422, "validation_failed")
	want(t, e.do("GET", "/api/v1/connections?status=new", tok, nil), 200, "")
	want(t, e.do("GET", "/api/v1/connections/abc", tok, nil), 404, "not_found")
	want(t, e.do("DELETE", "/api/v1/connections/1", tok, nil), 204, "")
	want(t, e.do("GET", "/api/v1/connections/1", tok, nil), 404, "not_found")
}

func TestProfileExperienceSkillsStats(t *testing.T) {
	e := newEnv(t)
	tok := e.login()

	want(t, e.do("PUT", "/api/v1/profile", tok, map[string]any{
		"name": "Me", "socials": []map[string]string{{"label": "GH", "url": "ftp://x"}}}), 422, "validation_failed")
	want(t, e.do("PUT", "/api/v1/profile", tok, map[string]any{
		"name": "Me", "available_for_work": true,
		"socials": []map[string]string{{"label": "GH", "url": "https://github.com/me"}}}), 200, "")
	var prof model.Profile
	e.do("GET", "/api/v1/profile", "", nil).json(&prof)
	if prof.Name != "Me" || !prof.AvailableForWork || len(prof.Socials) != 1 {
		t.Fatalf("profile: %+v", prof)
	}

	// end_date must not precede start_date.
	want(t, e.do("POST", "/api/v1/experience", tok, map[string]any{
		"kind": "work", "organization": "X", "title": "Y", "start_date": "2024-05-01", "end_date": "2023-01-01"}), 422, "validation_failed")
	want(t, e.do("POST", "/api/v1/experience", tok, map[string]any{
		"kind": "work", "organization": "X", "title": "Y", "start_date": "2024-05-01"}), 201, "")

	want(t, e.do("POST", "/api/v1/skills", tok, map[string]any{"name": "Go", "level": 9}), 422, "validation_failed")
	want(t, e.do("POST", "/api/v1/skills", tok, map[string]any{"name": "Go", "level": 5}), 201, "")
	want(t, e.do("POST", "/api/v1/skills", tok, map[string]any{"name": "Go", "level": 4}), 409, "conflict")

	var st model.Stats
	e.do("GET", "/api/v1/stats", tok, nil).json(&st)
	if st.Projects.ByStatus["deployed"] != 0 || len(st.Projects.ByStatus) != len(model.ProjectStatuses) {
		t.Fatalf("stats: %+v", st)
	}
}

func TestConsistentErrorsAndHeaders(t *testing.T) {
	e := newEnv(t)

	r := e.do("GET", "/api/v1/nope", "", nil)
	want(t, r, 404, "not_found")
	if r.Header().Get("X-Request-Id") == "" || r.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing request id or security headers")
	}

	r = e.do("DELETE", "/api/v1/projects", "", nil)
	want(t, r, 405, "method_not_allowed")
	if a := r.Header().Get("Allow"); a != "GET, HEAD, POST" {
		t.Errorf("Allow = %q", a)
	}

	// Content-Type enforcement.
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"password":"x"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	want(t, resp{rec}, 415, "unsupported_media_type")

	// Oversized body.
	big := `{"password":"` + strings.Repeat("a", 2<<20) + `"}`
	want(t, e.do("POST", "/api/v1/auth/login", "", big), 413, "payload_too_large")

	// Inbound request ids are echoed when sane.
	req = httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("X-Request-ID", "trace-12345678")
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-Id") != "trace-12345678" {
		t.Error("request id not propagated")
	}
}

func TestTerminalCardAndBadge(t *testing.T) {
	e := newEnv(t)
	tok := e.login()
	want(t, e.do("POST", "/api/v1/projects", tok, validProject), 201, "")

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("User-Agent", "curl/8.5.0")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") ||
		!strings.Contains(body, "Demo App") || !strings.Contains(body, "/api/v1/connections") {
		t.Fatalf("card: %s", body)
	}

	// Plain mode must have no ANSI escapes and a perfectly square box.
	r := e.do("GET", "/card?color=false", "", nil)
	if strings.Contains(r.Body.String(), "\x1b[") {
		t.Fatal("ANSI codes in plain card")
	}
	for _, line := range strings.Split(r.Body.String(), "\n") {
		if strings.HasPrefix(line, "│") || strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "├") || strings.HasPrefix(line, "╰") {
			if n := len([]rune(line)); n != 66 {
				t.Errorf("box line has width %d: %q", n, line)
			}
		}
	}

	r = e.do("GET", "/api/v1/projects/demo-app/badge.svg", "", nil)
	want(t, r, 200, "")
	if r.Header().Get("Content-Type") != "image/svg+xml; charset=utf-8" || !strings.Contains(r.Body.String(), "deployed") {
		t.Fatalf("badge: %s", r.Body)
	}
}

// The OpenAPI document must describe exactly the routes the server registers.
func TestSpecMatchesRoutes(t *testing.T) {
	e := newEnv(t)

	pathRe := regexp.MustCompile(`^  (/\S*):\s*$`)
	methodRe := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	documented := map[string]bool{}
	inPaths, cur := false, ""
	for _, line := range strings.Split(string(docs.Spec), "\n") {
		switch {
		case line == "paths:":
			inPaths = true
		case inPaths && line != "" && line[0] != ' ' && line[0] != '#':
			inPaths = false
		case inPaths:
			if m := pathRe.FindStringSubmatch(line); m != nil {
				cur = m[1]
			} else if m := methodRe.FindStringSubmatch(line); m != nil {
				documented[strings.ToUpper(m[1])+" "+cur] = true
			}
		}
	}

	registered := map[string]bool{}
	for _, r := range e.srv.Routes() {
		registered[strings.Replace(r, "/{$}", "/", 1)] = true
	}
	for r := range registered {
		if !documented[r] {
			t.Errorf("route %q is not documented in openapi.yaml", r)
		}
	}
	for d := range documented {
		if !registered[d] {
			t.Errorf("openapi.yaml documents %q but no such route exists", d)
		}
	}
}
