package api_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"portfolio-api/internal/seed"
)

func seeded(t *testing.T) (*env, string) {
	t.Helper()
	e := newEnv(t)
	tok := e.login()
	if err := seed.Apply(e.h, tok, seed.Initial); err != nil {
		t.Fatalf("seed.Apply: %v", err)
	}
	return e, tok
}

type page struct {
	Project   struct{ Slug string } `json:"project"`
	Blocks    []map[string]any      `json:"blocks"`
	AdminView bool                  `json:"admin_view"`
}

func getPage(t *testing.T, e *env, slug, tok string) page {
	t.Helper()
	r := e.do("GET", "/api/v1/projects/"+slug+"/case-study", tok, nil)
	want(t, r, 200, "")
	var p page
	r.json(&p)
	return p
}

func TestSeedFileLoadsThroughAPI(t *testing.T) {
	e, tok := seeded(t)

	var list struct {
		Data []struct {
			Slug, Status string
			StatusDetail string  `json:"status_detail"`
			EndedAt      *string `json:"ended_at"`
		}
		Meta struct{ Total int }
	}
	r := e.do("GET", "/api/v1/projects?sort=latest&limit=3", "", nil)
	want(t, r, 200, "")
	r.json(&list)
	if list.Meta.Total != 3 || list.Data[0].Slug != "engineering-association-platform" {
		t.Fatalf("latest sort: %+v", list)
	}

	// The case study round-trips: public sees no todo blocks, admin sees all.
	pub := getPage(t, e, "engineering-association-platform", "")
	adm := getPage(t, e, "engineering-association-platform", tok)
	if pub.AdminView || !adm.AdminView {
		t.Fatalf("admin_view flags wrong: pub=%v adm=%v", pub.AdminView, adm.AdminView)
	}
	if len(adm.Blocks) != 10 || len(pub.Blocks) != 6 {
		t.Fatalf("blocks: admin %d (want 10), public %d (want 6)", len(adm.Blocks), len(pub.Blocks))
	}
	for _, b := range pub.Blocks {
		if b["type"] == "todo" {
			t.Fatal("todo block leaked to the public")
		}
	}
	// Diagram flags survive.
	var sawDiagram bool
	for _, b := range adm.Blocks {
		if b["type"] == "diagram" {
			sawDiagram = true
			d := b["diagram"].(map[string]any)
			if v, ok := d["verified"].(bool); !ok || v {
				t.Fatalf("diagram verified = %v, want false", d["verified"])
			}
		}
	}
	if !sawDiagram {
		t.Fatal("no diagram block")
	}
	// The list says which projects have something to link to.
	flags := map[string]bool{}
	var all struct {
		Data []struct {
			Slug         string
			HasCaseStudy bool `json:"has_case_study"`
		}
	}
	e.do("GET", "/api/v1/projects", "", nil).json(&all)
	for _, p := range all.Data {
		flags[p.Slug] = p.HasCaseStudy
	}
	if !flags["stride"] || !flags["engineering-association-platform"] || flags["botanical-utility-drone"] {
		t.Fatalf("has_case_study flags: %v", flags)
	}
	// A project without a case study returns an empty list, not an error.
	if p := getPage(t, e, "botanical-utility-drone", ""); len(p.Blocks) != 0 {
		t.Fatalf("expected no blocks, got %d", len(p.Blocks))
	}
}

func TestSearchFiltersAndFacets(t *testing.T) {
	e, _ := seeded(t)
	count := func(q string) int {
		r := e.do("GET", "/api/v1/projects?"+q, "", nil)
		want(t, r, 200, "")
		var l struct{ Meta struct{ Total int } }
		r.json(&l)
		return l.Meta.Total
	}
	if n := count("q=flutter"); n != 1 {
		t.Errorf("q=flutter (technology match): %d", n)
	}
	if n := count("q=khartoum"); n != 1 {
		t.Errorf("q=khartoum: %d", n)
	}
	if n := count("status=released"); n != 1 {
		t.Errorf("status=released: %d", n)
	}
	if n := count("tech=go&tech=mysql"); n != 1 {
		t.Errorf("tech=go&tech=mysql: %d", n)
	}
	if n := count("tech=go&tech=rust"); n != 0 {
		t.Errorf("tech go+rust should AND to 0, got %d", n)
	}
	if n := count("q=100%25"); n != 0 { // % is escaped, not a wildcard
		t.Errorf("wildcard leaked: %d", n)
	}
	want(t, e.do("GET", "/api/v1/projects?sort=bogus", "", nil), 422, "validation_failed")

	var f struct {
		Statuses []struct {
			Value string
			Count int
		}
		Tech []struct {
			Value string
			Count int
		}
	}
	r := e.do("GET", "/api/v1/projects/facets", "", nil)
	want(t, r, 200, "")
	r.json(&f)
	if len(f.Statuses) != 3 || f.Statuses[0].Value != "in_development" {
		t.Errorf("statuses: %+v", f.Statuses)
	}
	if len(f.Tech) == 0 || f.Tech[0].Count < 1 {
		t.Errorf("tech facets: %+v", f.Tech)
	}
	// "facets" can't be used as a project slug.
	tok := e.login()
	want(t, e.do("POST", "/api/v1/projects", tok, map[string]any{
		"slug": "facets", "name": "x", "role": "r", "status": "planned"}), 422, "validation_failed")
}

func TestProjectNewFieldsValidation(t *testing.T) {
	e := newEnv(t)
	tok := e.login()
	ok := map[string]any{"name": "A", "role": "r", "status": "released", "status_detail": "v1.0.0",
		"started_at": "2025-11", "ended_at": "2026-10-05", "release_url": "https://example.com/r", "note": "n"}
	want(t, e.do("POST", "/api/v1/projects", tok, ok), 201, "")

	bad := func(k string, v any) {
		t.Helper()
		body := map[string]any{"slug": "b-" + k, "name": "B", "role": "r", "status": "planned"}
		body["started_at"] = "2025-11"
		body[k] = v
		want(t, e.do("POST", "/api/v1/projects", tok, body), 422, "validation_failed")
	}
	bad("ended_at", "2025-10")         // before start
	bad("ended_at", "soon")            // not a date
	bad("release_url", "javascript:1") // unsafe
	bad("started_at", "2025-13")
}

func TestCaseStudyBlockCRUD(t *testing.T) {
	e := newEnv(t)
	tok := e.login()
	want(t, e.do("POST", "/api/v1/projects", tok, map[string]any{
		"name": "P", "role": "r", "status": "planned"}), 201, "")
	base := "/api/v1/projects/p/case-study"

	// Anonymous writes are refused.
	want(t, e.do("POST", base+"/blocks", "", map[string]any{"type": "todo", "title": "t", "hint": "h"}), 401, "unauthorized")

	add := func(body map[string]any) float64 {
		t.Helper()
		r := e.do("POST", base+"/blocks", tok, body)
		want(t, r, 201, "")
		var b map[string]any
		r.json(&b)
		return b["id"].(float64)
	}
	a := add(map[string]any{"type": "text", "title": "Overview", "paragraphs": []string{"hello"}})
	b := add(map[string]any{"type": "todo", "title": "Later", "hint": "write this"})
	c := add(map[string]any{"type": "list", "title": "Draft list", "draft": true, "position": 0,
		"items": []any{"x", map[string]any{"title": "T", "text": "body"}}})

	order := func(tk string) []float64 {
		var ids []float64
		for _, bl := range getPage(t, e, "p", tk).Blocks {
			ids = append(ids, bl["id"].(float64))
		}
		return ids
	}
	if got := order(tok); fmt.Sprint(got) != fmt.Sprint([]float64{c, a, b}) {
		t.Fatalf("admin order = %v, want [%v %v %v]", got, c, a, b)
	}
	if got := order(""); fmt.Sprint(got) != fmt.Sprint([]float64{a}) {
		t.Fatalf("public order = %v, want only [%v]", got, a)
	}

	// Move the todo to the front and un-draft the list.
	want(t, e.do("PUT", fmt.Sprintf("%s/blocks/%d", base, int(b)), tok, map[string]any{
		"type": "todo", "title": "Later", "hint": "write this", "position": 0}), 200, "")
	want(t, e.do("PUT", fmt.Sprintf("%s/blocks/%d", base, int(c)), tok, map[string]any{
		"type": "list", "title": "List", "items": []string{"x"}}), 200, "")
	if got := order(tok); fmt.Sprint(got) != fmt.Sprint([]float64{b, c, a}) {
		t.Fatalf("after move = %v", got)
	}
	if got := order(""); fmt.Sprint(got) != fmt.Sprint([]float64{c, a}) {
		t.Fatalf("public after undraft = %v", got)
	}

	// Delete closes the gap; unknown / foreign ids are 404.
	want(t, e.do("DELETE", fmt.Sprintf("%s/blocks/%d", base, int(b)), tok, nil), 204, "")
	want(t, e.do("DELETE", fmt.Sprintf("%s/blocks/%d", base, int(b)), tok, nil), 404, "not_found")
	if got := order(tok); fmt.Sprint(got) != fmt.Sprint([]float64{c, a}) {
		t.Fatalf("after delete = %v", got)
	}

	// Replace-all reorders and clears.
	r := e.do("PUT", base, tok, map[string]any{"blocks": []any{
		map[string]any{"type": "code", "title": "Snippet", "language": "go", "code": "fmt.Println()"},
		map[string]any{"type": "text", "title": "Overview", "paragraphs": []string{"hello"}},
	}})
	want(t, r, 200, "")
	if n := len(getPage(t, e, "p", tok).Blocks); n != 2 {
		t.Fatalf("after replace: %d blocks", n)
	}
	want(t, e.do("PUT", base, tok, map[string]any{"blocks": []any{}}), 200, "")
	want(t, e.do("PUT", base, tok, map[string]any{}), 422, "validation_failed")

	// Deleting the project cascades to its blocks (no orphans, no FK error).
	add(map[string]any{"type": "todo", "title": "t", "hint": "h"})
	want(t, e.do("DELETE", "/api/v1/projects/p", tok, nil), 204, "")
}

func TestCaseStudyValidation(t *testing.T) {
	e := newEnv(t)
	tok := e.login()
	want(t, e.do("POST", "/api/v1/projects", tok, map[string]any{
		"name": "P", "role": "r", "status": "planned"}), 201, "")
	put := func(blocks ...any) resp {
		return e.do("PUT", "/api/v1/projects/p/case-study", tok, map[string]any{"blocks": blocks})
	}
	fields := func(r resp) string {
		var b struct {
			Error struct{ Details []struct{ Field string } }
		}
		r.json(&b)
		var out []string
		for _, d := range b.Error.Details {
			out = append(out, d.Field)
		}
		return strings.Join(out, ",")
	}

	node := func(id string, x int) map[string]any {
		return map[string]any{"id": id, "label": id, "x": x, "y": 10}
	}
	cases := []struct {
		name  string
		block map[string]any
		field string
	}{
		{"unknown type", map[string]any{"type": "video", "title": "t"}, "blocks[0].type"},
		{"missing title", map[string]any{"type": "text", "paragraphs": []string{"x"}}, "blocks[0].title"},
		{"unknown field", map[string]any{"type": "text", "title": "t", "paragraphs": []string{"x"}, "html": "<b>"}, "blocks[0].html"},
		{"field of another type", map[string]any{"type": "text", "title": "t", "paragraphs": []string{"x"}, "hint": "h"}, "blocks[0].hint"},
		{"empty paragraphs", map[string]any{"type": "text", "title": "t", "paragraphs": []string{}}, "blocks[0].paragraphs"},
		{"bad language", map[string]any{"type": "code", "title": "t", "language": "go lang!", "code": "x"}, "blocks[0].language"},
		{"unsafe image", map[string]any{"type": "gallery", "title": "t",
			"images": []any{map[string]any{"src": "javascript:alert(1)", "alt": "a"}}}, "blocks[0].images[0].src"},
		{"protocol-relative image", map[string]any{"type": "gallery", "title": "t",
			"images": []any{map[string]any{"src": "//evil.example/x.png", "alt": "a"}}}, "blocks[0].images[0].src"},
		{"dangling edge", map[string]any{"type": "diagram", "title": "t", "diagram": map[string]any{
			"width": 400, "height": 200, "nodes": []any{node("a", 10)},
			"edges": []any{map[string]any{"from": "a", "to": "ghost"}}}}, "blocks[0].diagram.edges[0].to"},
		{"duplicate node id", map[string]any{"type": "diagram", "title": "t", "diagram": map[string]any{
			"width": 400, "height": 200, "nodes": []any{node("a", 10), node("a", 200)}, "edges": []any{}}}, "blocks[0].diagram.nodes[1].id"},
		{"node off canvas", map[string]any{"type": "diagram", "title": "t", "diagram": map[string]any{
			"width": 400, "height": 200, "nodes": []any{node("a", 300)}, "edges": []any{}}}, "blocks[0].diagram.nodes[0]"},
	}
	for _, c := range cases {
		r := put(c.block)
		if r.Code != 422 {
			t.Errorf("%s: status %d, body %s", c.name, r.Code, r.Body)
			continue
		}
		if f := fields(r); !strings.Contains(f, c.field) {
			t.Errorf("%s: fields %q do not include %q", c.name, f, c.field)
		}
	}
	// One bad block reports its index; nothing is stored.
	r := put(map[string]any{"type": "todo", "title": "ok", "hint": "h"}, map[string]any{"type": "text", "title": "t"})
	want(t, r, 422, "validation_failed")
	if f := fields(r); !strings.Contains(f, "blocks[1].") {
		t.Errorf("index missing: %q", f)
	}
	if n := len(getPage(t, e, "p", tok).Blocks); n != 0 {
		t.Errorf("a failed replace stored %d blocks", n)
	}
}

// ---- CV -------------------------------------------------------------------

func pdf(extra string) []byte {
	return []byte("%PDF-1.4\n% test " + extra + "\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
}

func (e *env) upload(token, filename string, content []byte) resp {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", filename)
	_, _ = fw.Write(content)
	_ = mw.Close()
	req := httptest.NewRequest("PUT", "/api/v1/cv", &buf)
	req.RemoteAddr = "203.0.113.7:4444"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{rec}
}

func TestCVVersioning(t *testing.T) {
	e := newEnv(t)
	tok := e.login()

	profileCV := func() string {
		var p struct {
			CVURL string `json:"cv_url"`
		}
		e.do("GET", "/api/v1/profile", "", nil).json(&p)
		return p.CVURL
	}

	// Nothing uploaded yet.
	want(t, e.do("GET", "/api/v1/cv", "", nil), 404, "not_found")
	want(t, e.do("GET", "/api/v1/cv/info", "", nil), 404, "not_found")
	if profileCV() != "" {
		t.Fatal("cv_url set before any upload")
	}

	// Auth and content checks.
	want(t, e.upload("", "cv.pdf", pdf("1")), 401, "unauthorized")
	want(t, e.upload(tok, "cv.pdf", []byte("<html>not a pdf</html>")), 422, "validation_failed")
	want(t, e.do("PUT", "/api/v1/cv", tok, `{"x":1}`), 400, "bad_request")

	// First version.
	v1 := pdf("one")
	r := e.upload(tok, `../../My CV (final).PDF`, v1)
	want(t, r, 201, "")
	var info struct {
		ID       int64
		Filename string
		Size     int64 `json:"size_bytes"`
	}
	r.json(&info)
	if info.ID != 1 || info.Filename != "My CV final.pdf" || info.Size != int64(len(v1)) {
		t.Fatalf("v1 info: %+v", info)
	}
	if profileCV() != "/api/v1/cv" {
		t.Fatalf("cv_url = %q", profileCV())
	}

	// Download: bytes, attachment header, ETag revalidation.
	d := e.do("GET", "/api/v1/cv", "", nil)
	want(t, d, 200, "")
	if !bytes.Equal(d.Body.Bytes(), v1) {
		t.Fatal("downloaded bytes differ")
	}
	if ct := d.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("content-type %q", ct)
	}
	if cd := d.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "My CV final.pdf") {
		t.Errorf("content-disposition %q", cd)
	}
	if in := e.do("GET", "/api/v1/cv?inline=1", "", nil); !strings.HasPrefix(in.Header().Get("Content-Disposition"), "inline;") {
		t.Errorf("inline disposition %q", in.Header().Get("Content-Disposition"))
	}
	etag := d.Header().Get("ETag")
	req := httptest.NewRequest("GET", "/api/v1/cv", nil)
	req.Header.Set("If-None-Match", etag)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != 304 {
		t.Errorf("conditional GET = %d, want 304", rec.Code)
	}

	// Identical re-upload is refused; a changed file becomes version 2.
	want(t, e.upload(tok, "cv.pdf", v1), 409, "conflict")
	v2 := pdf("two")
	want(t, e.upload(tok, "cv.pdf", v2), 201, "")
	if got := e.do("GET", "/api/v1/cv", "", nil); !bytes.Equal(got.Body.Bytes(), v2) {
		t.Fatal("current CV is not the newest upload")
	}

	// Old versions are kept: listed, downloadable by admins, still on disk.
	want(t, e.do("GET", "/api/v1/cv/versions", "", nil), 401, "unauthorized")
	var list struct{ Data []struct{ ID int64 } }
	lr := e.do("GET", "/api/v1/cv/versions", tok, nil)
	want(t, lr, 200, "")
	lr.json(&list)
	if len(list.Data) != 2 || list.Data[0].ID != 2 {
		t.Fatalf("versions: %+v", list)
	}
	if old := e.do("GET", "/api/v1/cv/versions/1", tok, nil); !bytes.Equal(old.Body.Bytes(), v1) {
		t.Fatal("version 1 bytes lost")
	}
	want(t, e.do("GET", "/api/v1/cv/versions/1", "", nil), 401, "unauthorized")
	want(t, e.do("GET", "/api/v1/cv/versions/99", tok, nil), 404, "not_found")
	files, _ := os.ReadDir(e.cvDir)
	if len(files) != 2 {
		t.Fatalf("cv dir has %d files, want 2 (no temp leftovers, nothing deleted)", len(files))
	}

	// Oversized and failed uploads leave nothing behind.
	want(t, e.upload(tok, "big.pdf", append(pdf("big"), make([]byte, 70<<10)...)), 413, "payload_too_large")
	if files, _ = os.ReadDir(e.cvDir); len(files) != 2 {
		t.Fatalf("oversized upload left files: %d", len(files))
	}
}
