-- 0001_init: core portfolio tables.
-- Timestamps are RFC 3339 UTC strings. Columns are declared TEXT (not DATETIME)
-- on purpose so every SQLite driver hands them back as plain strings.

CREATE TABLE projects (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    slug         TEXT    NOT NULL UNIQUE,
    name         TEXT    NOT NULL,
    summary      TEXT    NOT NULL DEFAULT '',
    role         TEXT    NOT NULL,
    status       TEXT    NOT NULL CHECK (status IN
                   ('planned','in_development','beta','deployed','maintenance','paused','archived')),
    architecture TEXT    NOT NULL DEFAULT '[]',          -- JSON array of strings
    license      TEXT    NOT NULL DEFAULT '',
    is_public    INTEGER NOT NULL DEFAULT 0 CHECK (is_public IN (0, 1)),
    code_url     TEXT    NOT NULL DEFAULT '',
    live_url     TEXT    NOT NULL DEFAULT '',
    overview     TEXT    NOT NULL DEFAULT '',
    featured     INTEGER NOT NULL DEFAULT 0 CHECK (featured IN (0, 1)),
    visible      INTEGER NOT NULL DEFAULT 1 CHECK (visible IN (0, 1)),
    sort_order   INTEGER NOT NULL DEFAULT 0,
    started_at   TEXT,                                    -- YYYY-MM-DD
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
);
CREATE INDEX idx_projects_listing ON projects (visible, sort_order);

-- "Connections": people reaching out through the contact form.
CREATE TABLE connections (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL,
    email      TEXT NOT NULL,
    subject    TEXT NOT NULL DEFAULT '',
    message    TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'new'
                 CHECK (status IN ('new','read','replied','archived','spam')),
    ip_hash    TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_connections_status ON connections (status, id);

-- Singleton profile row (id is pinned to 1).
CREATE TABLE profile (
    id                 INTEGER PRIMARY KEY CHECK (id = 1),
    name               TEXT    NOT NULL DEFAULT '',
    headline           TEXT    NOT NULL DEFAULT '',
    bio                TEXT    NOT NULL DEFAULT '',
    location           TEXT    NOT NULL DEFAULT '',
    email              TEXT    NOT NULL DEFAULT '',
    avatar_url         TEXT    NOT NULL DEFAULT '',
    resume_url         TEXT    NOT NULL DEFAULT '',
    available_for_work INTEGER NOT NULL DEFAULT 0 CHECK (available_for_work IN (0, 1)),
    socials            TEXT    NOT NULL DEFAULT '[]',     -- JSON array of {label,url}
    updated_at         TEXT    NOT NULL
);
INSERT INTO profile (id, updated_at) VALUES (1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

CREATE TABLE experience (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    kind         TEXT NOT NULL CHECK (kind IN ('work','education','volunteer','award')),
    organization TEXT NOT NULL,
    title        TEXT NOT NULL,
    location     TEXT NOT NULL DEFAULT '',
    start_date   TEXT NOT NULL,                           -- YYYY-MM-DD
    end_date     TEXT,                                    -- NULL = ongoing
    description  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_experience_start ON experience (start_date);

CREATE TABLE skills (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL,
    category   TEXT    NOT NULL DEFAULT 'General',
    level      INTEGER NOT NULL CHECK (level BETWEEN 1 AND 5),
    sort_order INTEGER NOT NULL DEFAULT 0,
    UNIQUE (category, name)
);
