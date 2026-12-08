// Package seed fills an empty database from a JSON file (initial.json by
// default, embedded in the binary) so the site has something to show on first
// run.
//
// The data is not written to the database directly. It is replayed through the
// real API handlers (PUT /profile, POST /projects, PUT .../case-study), so the
// seed file is held to exactly the same validation as anything sent over HTTP
// and can never put the database in a state the API would refuse.
package seed

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"

	"portfolio-api/internal/store"
)

// Initial is the embedded default seed file.
//
//go:embed initial.json
var Initial []byte

type file struct {
	Profile  json.RawMessage   `json:"profile"`
	Projects []json.RawMessage `json:"projects"`
}

// ShouldSeed reports whether the database has no projects yet.
func ShouldSeed(ctx context.Context, st *store.Store) (bool, error) {
	_, total, err := st.ListProjects(ctx, store.ProjectFilter{IncludeHidden: true, Limit: 1})
	return total == 0, err
}

// Apply replays data through h using the given admin bearer token. A project
// may carry a "case_study" array of blocks next to its normal fields.
func Apply(h http.Handler, token string, data []byte) error {
	var f file
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return fmt.Errorf("seed file: %w", err)
	}

	if len(f.Profile) > 0 {
		if err := call(h, token, http.MethodPut, "/api/v1/profile", f.Profile); err != nil {
			return fmt.Errorf("profile: %w", err)
		}
	}
	for i, raw := range f.Projects {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(raw, &m); err != nil {
			return fmt.Errorf("projects[%d]: %w", i, err)
		}
		study := m["case_study"]
		delete(m, "case_study")
		body, _ := json.Marshal(m)

		var created struct {
			Slug string `json:"slug"`
		}
		if err := callInto(h, token, http.MethodPost, "/api/v1/projects", body, &created); err != nil {
			return fmt.Errorf("projects[%d]: %w", i, err)
		}
		if len(study) > 0 {
			payload := append(append([]byte(`{"blocks":`), study...), '}')
			path := "/api/v1/projects/" + url.PathEscape(created.Slug) + "/case-study"
			if err := call(h, token, http.MethodPut, path, payload); err != nil {
				return fmt.Errorf("projects[%d] (%s) case study: %w", i, created.Slug, err)
			}
		}
	}
	return nil
}

func call(h http.Handler, token, method, path string, body []byte) error {
	return callInto(h, token, method, path, body, nil)
}

func callInto(h http.Handler, token, method, path string, body []byte, out any) error {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		return fmt.Errorf("%s %s -> %d: %s", method, path, rec.Code, bytes.TrimSpace(rec.Body.Bytes()))
	}
	if out != nil {
		return json.Unmarshal(rec.Body.Bytes(), out)
	}
	return nil
}
