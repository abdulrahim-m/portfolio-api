// Package model holds the plain domain types shared by the store and the API.
// Nothing in here knows about HTTP or SQL.
package model

import "time"

// ---- Projects -------------------------------------------------------------

type ProjectStatus string

const (
	StatusPlanned       ProjectStatus = "planned"
	StatusInDevelopment ProjectStatus = "in_development"
	StatusBeta          ProjectStatus = "beta"
	StatusDeployed      ProjectStatus = "deployed" // running in production
	StatusMaintenance   ProjectStatus = "maintenance"
	StatusPaused        ProjectStatus = "paused"
	StatusArchived      ProjectStatus = "archived"
)

// ProjectStatuses lists every valid status in lifecycle order.
var ProjectStatuses = []ProjectStatus{
	StatusPlanned, StatusInDevelopment, StatusBeta, StatusDeployed,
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
	Architecture []string      `json:"architecture"` // languages, frameworks, tools
	License      string        `json:"license"`
	IsPublic     bool          `json:"is_public"` // source code is publicly available
	CodeURL      string        `json:"code_url"`
	LiveURL      string        `json:"live_url"`
	Overview     string        `json:"overview"`
	Featured     bool          `json:"featured"`
	Visible      bool          `json:"visible"` // shown on the public site (false = draft)
	SortOrder    int           `json:"sort_order"`
	StartedAt    *string       `json:"started_at"` // YYYY-MM-DD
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
	ResumeURL        string    `json:"resume_url"`
	AvailableForWork bool      `json:"available_for_work"`
	Socials          []Social  `json:"socials"`
	UpdatedAt        time.Time `json:"updated_at"`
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
