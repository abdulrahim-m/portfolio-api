// Package card renders the portfolio as a terminal "business card".
// `curl https://your-site` returns it. It's the API's easter egg.
package card

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"portfolio-api/internal/model"
)

const (
	contentWidth = 60 // visible characters between the side padding
	maxProjects  = 5
)

type Options struct {
	Color   bool
	BaseURL string // e.g. https://example.com (no trailing slash)
}

// ANSI SGR codes.
const (
	bold   = "1"
	dim    = "2"
	red    = "31"
	green  = "32"
	yellow = "33"
	blue   = "34"
	cyan   = "36"
	gray   = "90"
)

type seg struct{ text, style string }

type renderer struct {
	b     strings.Builder
	color bool
}

func (r *renderer) paint(s, style string) string {
	if !r.color || style == "" || s == "" {
		return s
	}
	return "\x1b[" + style + "m" + s + "\x1b[0m"
}

// row writes one boxed line, padding by *visible* width so colour codes never skew the border.
func (r *renderer) row(segs ...seg) {
	visible := 0
	var body strings.Builder
	for _, s := range segs {
		visible += utf8.RuneCountInString(s.text)
		body.WriteString(r.paint(s.text, s.style))
	}
	pad := contentWidth - visible
	if pad < 0 {
		pad = 0
	}
	r.b.WriteString(r.paint("│", gray) + "  " + body.String() + strings.Repeat(" ", pad) + "  " + r.paint("│", gray) + "\n")
}

func (r *renderer) rule(l, fill, rr string) {
	r.b.WriteString(r.paint(l+strings.Repeat(fill, contentWidth+4)+rr, gray) + "\n")
}

func (r *renderer) blank() { r.row() }

func clip(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n-1]) + "…"
}

func statusLook(s model.ProjectStatus) (symbol, style string) {
	switch s {
	case model.StatusDeployed:
		return "●", green
	case model.StatusBeta:
		return "◑", cyan
	case model.StatusInDevelopment:
		return "◐", yellow
	case model.StatusMaintenance:
		return "●", blue
	case model.StatusPaused:
		return "◌", gray
	case model.StatusArchived:
		return "○", gray
	default: // planned
		return "○", gray
	}
}

func label(s model.ProjectStatus) string { return strings.ReplaceAll(string(s), "_", " ") }

// Render builds the card for a profile and its visible projects.
func Render(p model.Profile, projects []model.Project, o Options) string {
	r := &renderer{color: o.Color}

	name := p.Name
	if name == "" {
		name = "Portfolio API"
	}

	r.rule("╭", "─", "╮")
	r.blank()
	r.row(seg{clip(name, contentWidth), bold})
	if p.Headline != "" {
		r.row(seg{clip(p.Headline, contentWidth), ""})
	}
	var meta []seg
	if p.Location != "" {
		meta = append(meta, seg{clip(p.Location, 30), gray})
	}
	if p.AvailableForWork {
		if len(meta) > 0 {
			meta = append(meta, seg{"  ·  ", gray})
		}
		meta = append(meta, seg{"● ", green}, seg{"available for work", ""})
	}
	if len(meta) > 0 {
		r.row(meta...)
	}
	r.blank()

	r.rule("├", "─", "┤")
	r.blank()
	r.row(seg{"PROJECTS", dim})
	r.blank()
	if len(projects) == 0 {
		r.row(seg{"(nothing here yet)", gray})
	}
	for i, pr := range projects {
		if i == maxProjects {
			r.row(seg{"… and " + strconv.Itoa(len(projects)-maxProjects) + " more at /api/v1/projects", gray})
			break
		}
		sym, style := statusLook(pr.Status)
		st := label(pr.Status)
		nameW := contentWidth - 3 - utf8.RuneCountInString(st) - 1
		nm := clip(pr.Name, nameW)
		gap := contentWidth - 3 - utf8.RuneCountInString(nm) - utf8.RuneCountInString(st)
		r.row(seg{sym + "  ", style}, seg{nm, bold}, seg{strings.Repeat(" ", gap), ""}, seg{st, style})
		if len(pr.Architecture) > 0 {
			r.row(seg{"   " + clip(strings.Join(pr.Architecture, " · "), contentWidth-3), gray})
		}
	}
	r.blank()

	if len(p.Socials) > 0 || p.Email != "" {
		r.rule("├", "─", "┤")
		r.blank()
		r.row(seg{"LINKS", dim})
		r.blank()
		for _, s := range p.Socials {
			lab := clip(s.Label, 12)
			r.row(seg{lab + strings.Repeat(" ", 13-utf8.RuneCountInString(lab)), cyan},
				seg{clip(s.URL, contentWidth-13), ""})
		}
		if p.Email != "" {
			r.row(seg{"email        ", cyan}, seg{clip(p.Email, contentWidth-13), ""})
		}
		r.blank()
	}
	r.rule("╰", "─", "╯")

	// The "say hello" command sits outside the box so it can be copied cleanly.
	base := o.BaseURL
	if base == "" {
		base = "http://localhost:8080"
	}
	r.b.WriteString("\n" + r.paint("Say hello from your terminal:", bold) + "\n\n")
	r.b.WriteString("  curl -X POST " + base + "/api/v1/connections \\\n")
	r.b.WriteString("    -H 'Content-Type: application/json' \\\n")
	r.b.WriteString("    -d '{\"name\":\"Your Name\",\"email\":\"you@example.com\",\"message\":\"Hi! Loved your site.\"}'\n\n")
	r.b.WriteString(r.paint("API docs: ", gray) + base + "/docs\n")
	return r.b.String()
}
