package store

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
)

// A database created by release 0001 must upgrade in place without losing data.
func TestUpgradeFrom0001(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(migrationFS, "migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`,
		string(body),
		`INSERT INTO schema_migrations VALUES ('0001_init', '2026-01-01T00:00:00Z')`,
		`INSERT INTO projects (slug, name, role, status, architecture, started_at, created_at, updated_at)
		 VALUES ('old', 'Old project', 'dev', 'deployed', '["Go"]', '2025-01-02', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`UPDATE profile SET name = 'Kept', resume_url = 'https://example.com/old.pdf'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("setup: %v\n%s", err, q)
		}
	}
	_ = db.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("upgrade failed: %v", err)
	}
	defer st.Close()
	ctx := context.Background()

	p, err := st.GetProject(ctx, "old")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Old project" || p.Status != "deployed" || len(p.Architecture) != 1 ||
		p.StartedAt == nil || *p.StartedAt != "2025-01-02" || p.EndedAt != nil || p.Note != "" {
		t.Fatalf("project not preserved: %+v", p)
	}
	pr, err := st.GetProfile(ctx)
	if err != nil || pr.Name != "Kept" || len(pr.PrimaryTech) != 0 {
		t.Fatalf("profile not preserved: %+v %v", pr, err)
	}
	// The rebuilt table accepts the new status, and blocks attach to old rows.
	if _, err := st.db.Exec(`UPDATE projects SET status = 'released' WHERE slug = 'old'`); err != nil {
		t.Fatalf("released status rejected: %v", err)
	}
	if _, err := st.db.Exec(`INSERT INTO case_study_blocks (project_id, position, type, data, created_at, updated_at)
		VALUES (?, 0, 'text', '{}', 'x', 'x')`, p.ID); err != nil {
		t.Fatalf("block insert: %v", err)
	}
	// Reopening is a no-op.
	st.Close()
	st2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	st2.Close()
}
