// Package model holds the plain domain types shared by the store and the API.
// Nothing in here knows about HTTP or SQL.
package model

import (
	"encoding/json"
	"time"
)

// ---- Projects -------------------------------------------------------------

type ProjectStatus string

const (
	StatusPlanned       ProjectStatus = "planned"
	StatusInDevelopment ProjectStatus = "in_development"
	StatusBeta          ProjectStatus = "beta"
	StatusDeployed      ProjectStatus = "deployed" // running in production
	StatusReleased      ProjectStatus = "released" // finished and shipped (e.g. a tagged release), not hosted
	StatusMaintenance   ProjectStatus = "maintenance"
	StatusPaused        ProjectStatus = "paused"
	StatusArchived      ProjectStatus = "archived"
)

// ProjectStatuses lists every valid status in lifecycle order.
var ProjectStatuses = []ProjectStatus{
	StatusPlanned, StatusInDevelopment, StatusBeta, StatusDeployed, StatusReleased,
	StatusMaintenance, StatusPaused, StatusArchived,
}

func (s ProjectStatus) Valid() bool {
	for _, v := range ProjectStatuses {
		if s == v {
			return true
		}
	}
	return false
}

type Project struct {
	ID           int64         `json:"id"`
	Slug         string        `json:"slug"`
	Name         string        `json:"name"`
	Summary      string        `json:"summary"`
	Role         string        `json:"role"`
	Status       ProjectStatus `json:"status"`
	StatusDetail string        `json:"status_detail"` // short text after the status, e.g. "v1.0.0"
	Architecture []string      `json:"architecture"`  // languages, frameworks, tools
	License      string        `json:"license"`
	IsPublic     bool          `json:"is_public"` // source code is publicly available
	CodeURL      string        `json:"code_url"`
	LiveURL      string        `json:"live_url"`
	ReleaseURL   string        `json:"release_url"`
	Overview     string        `json:"overview"`
	Note         string        `json:"note"` // muted line for projects with nothing to link to yet
	Featured     bool          `json:"featured"`
	Visible      bool          `json:"visible"` // shown on the public site (false = draft)
	SortOrder    int           `json:"sort_order"`
	StartedAt    *string       `json:"started_at"`     // YYYY-MM or YYYY-MM-DD
	EndedAt      *string       `json:"ended_at"`       // same format; null = ongoing or unknown
	HasCaseStudy bool          `json:"has_case_study"` // computed: a write-up exists to link to
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

// ---- Connections (contact-form messages) ----------------------------------

type ConnectionStatus string

const (
	ConnNew      ConnectionStatus = "new"
	ConnRead     ConnectionStatus = "read"
	ConnReplied  ConnectionStatus = "replied"
	ConnArchived ConnectionStatus = "archived"
	ConnSpam     ConnectionStatus = "spam"
)

var ConnectionStatuses = []ConnectionStatus{ConnNew, ConnRead, ConnReplied, ConnArchived, ConnSpam}

func (s ConnectionStatus) Valid() bool {
	for _, v := range ConnectionStatuses {
		if s == v {
			return true
		}
	}
	return false
}

type Connection struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	Email     string           `json:"email"`
	Subject   string           `json:"subject"`
	Message   string           `json:"message"`
	Status    ConnectionStatus `json:"status"`
	IPHash    string           `json:"ip_hash"` // salted hash, never the raw address
	UserAgent string           `json:"user_agent"`
	CreatedAt time.Time        `json:"created_at"`
	UpdatedAt time.Time        `json:"updated_at"`
}

// ---- Profile ---------------------------------------------------------------

type Social struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Profile is a singleton: there is exactly one row.
type Profile struct {
	Name             string    `json:"name"`
	Headline         string    `json:"headline"`
	Bio              string    `json:"bio"`
	Location         string    `json:"location"`
	Email            string    `json:"email"`
	AvatarURL        string    `json:"avatar_url"`
	Intro            string    `json:"intro"`
	PrimaryTech      []string  `json:"primary_tech"`
	CVURL            string    `json:"cv_url"` // computed: "/api/v1/cv" once a CV has been uploaded, else ""
	AvailableForWork bool      `json:"available_for_work"`
	Socials          []Social  `json:"socials"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ---- Case studies ----------------------------------------------------------

type BlockType string

const (
	BlockText     BlockType = "text"
	BlockList     BlockType = "list"
	BlockStack    BlockType = "stack"
	BlockDiagram  BlockType = "diagram"
	BlockCode     BlockType = "code"
	BlockGallery  BlockType = "gallery"
	BlockTimeline BlockType = "timeline"
	BlockTodo     BlockType = "todo" // owner-only reminder; never served to the public
)

// Block is one entry in a project's case study. Data is the type-specific
// JSON object (already validated), which includes "type" and "title".
type Block struct {
	ID        int64           `json:"-"`
	ProjectID int64           `json:"-"`
	Position  int             `json:"-"`
	Type      BlockType       `json:"-"`
	Draft     bool            `json:"-"`
	Data      json.RawMessage `json:"-"`
	CreatedAt time.Time       `json:"-"`
	UpdatedAt time.Time       `json:"-"`
}

// MarshalJSON flattens the block into the shape clients use:
// {"id":1,"position":0,"draft":false,"type":"text","title":"...", ...payload}.
func (b Block) MarshalJSON() ([]byte, error) {
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(b.Data, &m); err != nil {
		return nil, err
	}
	put := func(k string, v any) { raw, _ := json.Marshal(v); m[k] = raw }
	put("id", b.ID)
	put("position", b.Position)
	put("draft", b.Draft)
	put("updated_at", b.UpdatedAt)
	return json.Marshal(m)
}

// ---- CV --------------------------------------------------------------------

type CVVersion struct {
	ID           int64     `json:"id"`
	OriginalName string    `json:"filename"`
	StoredName   string    `json:"-"` // on-disk name, chosen by the server
	SizeBytes    int64     `json:"size_bytes"`
	SHA256       string    `json:"sha256"`
	UploadedAt   time.Time `json:"uploaded_at"`
}

// ---- Experience & skills ---------------------------------------------------

type ExperienceKind string

const (
	KindWork      ExperienceKind = "work"
	KindEducation ExperienceKind = "education"
	KindVolunteer ExperienceKind = "volunteer"
	KindAward     ExperienceKind = "award"
)

var ExperienceKinds = []ExperienceKind{KindWork, KindEducation, KindVolunteer, KindAward}

func (k ExperienceKind) Valid() bool {
	for _, v := range ExperienceKinds {
		if k == v {
			return true
		}
	}
	return false
}

type Experience struct {
	ID           int64          `json:"id"`
	Kind         ExperienceKind `json:"kind"`
	Organization string         `json:"organization"`
	Title        string         `json:"title"`
	Location     string         `json:"location"`
	StartDate    string         `json:"start_date"` // YYYY-MM-DD
	EndDate      *string        `json:"end_date"`   // null = ongoing
	Description  string         `json:"description"`
}

type Skill struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Level     int    `json:"level"` // 1 (familiar) .. 5 (expert)
	SortOrder int    `json:"sort_order"`
}

// ---- Stats -----------------------------------------------------------------

type Stats struct {
	Projects    ProjectStats    `json:"projects"`
	Connections ConnectionStats `json:"connections"`
}

type ProjectStats struct {
	Total    int            `json:"total"`
	Visible  int            `json:"visible"`
	ByStatus map[string]int `json:"by_status"`
}

type ConnectionStats struct {
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}
