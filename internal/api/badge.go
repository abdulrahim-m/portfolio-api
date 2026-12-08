package api

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"unicode/utf8"

	"portfolio-api/internal/model"
)

// Shields-style status colours.
var badgeColors = map[model.ProjectStatus]string{
	model.StatusDeployed:      "#2ea44f",
	model.StatusBeta:          "#0e8a9c",
	model.StatusInDevelopment: "#dfb317",
	model.StatusMaintenance:   "#007ec6",
	model.StatusPaused:        "#9f9f9f",
	model.StatusArchived:      "#6e7781",
	model.StatusPlanned:       "#8250df",
}

// GET /api/v1/projects/{slug}/badge.svg: drop it into a README to show live project status:
//
//	![status](https://your-site/api/v1/projects/my-app/badge.svg)
func (s *Server) projectBadge(w http.ResponseWriter, r *http.Request) error {
	p, err := s.visibleProject(r)
	if err != nil {
		return err
	}
	value := strings.ReplaceAll(string(p.Status), "_", " ")
	svg := renderBadge("status", value, badgeColors[p.Status])

	h := w.Header()
	h.Set("Content-Type", "image/svg+xml; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=300")
	_, err = w.Write([]byte(svg))
	return err
}

func badgeTextWidth(s string) int { return int(float64(utf8.RuneCountInString(s))*6.8) + 12 }

func renderBadge(label, value, color string) string {
	lw, rw := badgeTextWidth(label), badgeTextWidth(value)
	total := lw + rw
	label, value = html.EscapeString(label), html.EscapeString(value)
	lx, rx := lw*10/2, (lw+rw/2)*10

	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="20" role="img" aria-label="%[4]s: %[5]s">
<title>%[4]s: %[5]s</title>
<linearGradient id="s" x2="0" y2="100%%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>
<clipPath id="r"><rect width="%[1]d" height="20" rx="3" fill="#fff"/></clipPath>
<g clip-path="url(#r)"><rect width="%[2]d" height="20" fill="#555"/><rect x="%[2]d" width="%[3]d" height="20" fill="%[6]s"/><rect width="%[1]d" height="20" fill="url(#s)"/></g>
<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" text-rendering="geometricPrecision" font-size="110">
<text x="%[7]d" y="150" fill="#010101" fill-opacity=".3" transform="scale(.1)">%[4]s</text><text x="%[7]d" y="140" transform="scale(.1)">%[4]s</text>
<text x="%[8]d" y="150" fill="#010101" fill-opacity=".3" transform="scale(.1)">%[5]s</text><text x="%[8]d" y="140" transform="scale(.1)">%[5]s</text>
</g></svg>
`, total, lw, rw, label, value, color, lx, rx)
}
