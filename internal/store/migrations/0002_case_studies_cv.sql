-- 0002: everything the public site needs to render itself from the API.
--   * projects: `released` status, ended_at, status_detail, release_url, note
--   * case_study_blocks: the ordered, typed blocks of a project's write-up
--   * cv_versions: metadata for CV files stored on disk (old versions are kept)
--   * profile: intro + primary_tech; the CV link is now computed from cv_versions

-- SQLite cannot alter a CHECK constraint, so projects is rebuilt. Nothing
-- references it yet (the blocks table is created afterwards), so this is safe
-- with foreign keys on.
CREATE TABLE projects_new (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    slug          TEXT    NOT NULL UNIQUE,
    name          TEXT    NOT NULL,
    summary       TEXT    NOT NULL DEFAULT '',
    role          TEXT    NOT NULL,
    status        TEXT    NOT NULL CHECK (status IN
                    ('planned','in_development','beta','deployed','released','maintenance','paused','archived')),
    status_detail TEXT    NOT NULL DEFAULT '',            -- short text shown after the status, e.g. "v1.0.0"
    architecture  TEXT    NOT NULL DEFAULT '[]',          -- JSON array of strings
    license       TEXT    NOT NULL DEFAULT '',
    is_public     INTEGER NOT NULL DEFAULT 0 CHECK (is_public IN (0, 1)),
    code_url      TEXT    NOT NULL DEFAULT '',
    live_url      TEXT    NOT NULL DEFAULT '',
    release_url   TEXT    NOT NULL DEFAULT '',
    overview      TEXT    NOT NULL DEFAULT '',
    note          TEXT    NOT NULL DEFAULT '',            -- muted line for projects with nothing to link to yet
    featured      INTEGER NOT NULL DEFAULT 0 CHECK (featured IN (0, 1)),
    visible       INTEGER NOT NULL DEFAULT 1 CHECK (visible IN (0, 1)),
    sort_order    INTEGER NOT NULL DEFAULT 0,
    started_at    TEXT,                                   -- YYYY-MM or YYYY-MM-DD
    ended_at      TEXT,                                   -- YYYY-MM or YYYY-MM-DD; NULL = ongoing / unknown
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
);
INSERT INTO projects_new
    (id, slug, name, summary, role, status, architecture, license, is_public, code_url, live_url,
     overview, featured, visible, sort_order, started_at, created_at, updated_at)
SELECT id, slug, name, summary, role, status, architecture, license, is_public, code_url, live_url,
     overview, featured, visible, sort_order, started_at, created_at, updated_at
FROM projects;
DROP TABLE projects;
ALTER TABLE projects_new RENAME TO projects;
CREATE INDEX idx_projects_listing ON projects (visible, sort_order);
CREATE INDEX idx_projects_started ON projects (visible, started_at);

-- One row per block. `data` holds the type-specific JSON (validated by the
-- casestudy package before it is written); `draft` hides a block from the public.
CREATE TABLE case_study_blocks (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    type       TEXT    NOT NULL CHECK (type IN
                 ('text','list','stack','diagram','code','gallery','timeline','todo')),
    draft      INTEGER NOT NULL DEFAULT 0 CHECK (draft IN (0, 1)),
    data       TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);
CREATE INDEX idx_blocks_project ON case_study_blocks (project_id, position);

-- CV files live on disk, named by the server; this table is the index. The
-- current CV is the newest row. Rows are never deleted: old CVs are kept.
CREATE TABLE cv_versions (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    original_name TEXT    NOT NULL,
    stored_name   TEXT    NOT NULL UNIQUE,
    size_bytes    INTEGER NOT NULL,
    sha256        TEXT    NOT NULL,
    uploaded_at   TEXT    NOT NULL
);

ALTER TABLE profile ADD COLUMN intro        TEXT NOT NULL DEFAULT '';
ALTER TABLE profile ADD COLUMN primary_tech TEXT NOT NULL DEFAULT '[]';   -- JSON array of strings
ALTER TABLE profile DROP COLUMN resume_url;
