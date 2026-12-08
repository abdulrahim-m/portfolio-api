// Package casestudy defines and validates the blocks that make up a project's
// write-up. Every block is a JSON object with a "type" and a "title"; the other
// fields depend on the type. Validation is strict (unknown fields are errors)
// so that whatever is stored can always be rendered by the site.
package casestudy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"portfolio-api/internal/httpx"
	"portfolio-api/internal/model"
)

// Limits keep pages renderable and the database small.
const (
	MaxBlocks     = 60
	maxTitle      = 120
	maxParagraphs = 20
	maxText       = 4000
	maxItems      = 40
	maxCode       = 20000
)

var (
	idRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	langRe = regexp.MustCompile(`^[a-z0-9+#._-]{1,30}$`)
)

var nodeKinds = map[string]bool{"client": true, "service": true, "data": true, "infra": true}

// Types lists the block types accepted by the API.
var Types = []model.BlockType{
	model.BlockText, model.BlockList, model.BlockStack, model.BlockDiagram,
	model.BlockCode, model.BlockGallery, model.BlockTimeline, model.BlockTodo,
}

// ---- payloads ---------------------------------------------------------------

type header struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Draft bool   `json:"draft,omitempty"`
	// Output-only fields a client may echo back from a GET; ignored on input.
	ID        *int64          `json:"id,omitempty"`
	Position  *int            `json:"position,omitempty"`
	UpdatedAt json.RawMessage `json:"updated_at,omitempty"`
}

type textBlock struct {
	header
	Paragraphs []string `json:"paragraphs"`
}

// ListItem is either a plain string or a {title, text} pair.
type ListItem struct {
	Plain string
	Title string
	Text  string
	pair  bool
}

func (l *ListItem) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &l.Plain)
	}
	var o struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		return err
	}
	l.pair, l.Title, l.Text = true, o.Title, o.Text
	return nil
}

func (l ListItem) MarshalJSON() ([]byte, error) {
	if !l.pair {
		return json.Marshal(l.Plain)
	}
	return json.Marshal(struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	}{l.Title, l.Text})
}

type listBlock struct {
	header
	Items []ListItem `json:"items"`
}

type stackGroup struct {
	Label string   `json:"label"`
	Items []string `json:"items"`
}
type stackBlock struct {
	header
	Groups []stackGroup `json:"groups"`
}

type codeBlock struct {
	header
	Language string `json:"language"`
	Code     string `json:"code"`
	Caption  string `json:"caption,omitempty"`
}

type galleryImage struct {
	Src     string `json:"src"`
	Alt     string `json:"alt"`
	Caption string `json:"caption,omitempty"`
}
type galleryBlock struct {
	header
	Images []galleryImage `json:"images"`
}

type timelineItem struct {
	Date string `json:"date"`
	Text string `json:"text"`
}
type timelineBlock struct {
	header
	Items []timelineItem `json:"items"`
}

type todoBlock struct {
	header
	Hint string `json:"hint"`
}

type diagramNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Sub   string `json:"sub,omitempty"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     *int   `json:"w,omitempty"`
	H     *int   `json:"h,omitempty"`
	Kind  string `json:"kind,omitempty"`
}
type diagramGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
}
type diagramEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}
type diagramSpec struct {
	Width    int            `json:"width"`
	Height   int            `json:"height"`
	Groups   []diagramGroup `json:"groups,omitempty"`
	Nodes    []diagramNode  `json:"nodes"`
	Edges    []diagramEdge  `json:"edges"`
	Verified bool           `json:"verified"`
}
type diagramBlock struct {
	header
	Caption string      `json:"caption,omitempty"`
	Diagram diagramSpec `json:"diagram"`
}

// Default node size; mirrors the renderer in the site.
const (
	defaultW = 160
	defaultH = 64
)

// ---- parsing ---------------------------------------------------------------

type checker struct {
	v      *httpx.Validator
	prefix string
}

func (c checker) field(name string) string {
	if c.prefix == "" {
		return name
	}
	return c.prefix + "." + name
}

func (c checker) text(name, s string, min, max int) {
	n := utf8.RuneCountInString(s)
	switch {
	case n == 0 && min >= 1:
		c.v.Add(c.field(name), "is required")
	case n < min:
		c.v.Add(c.field(name), fmt.Sprintf("must be at least %d characters", min))
	case n > max:
		c.v.Add(c.field(name), fmt.Sprintf("must be at most %d characters", max))
	}
}

func (c checker) count(name string, n, min, max int) {
	switch {
	case n < min:
		c.v.Add(c.field(name), fmt.Sprintf("must have at least %d entr%s", min, plural(min)))
	case n > max:
		c.v.Add(c.field(name), fmt.Sprintf("must have at most %d entries", max))
	}
}

func plural(n int) string {
	if n == 1 {
		return "y"
	}
	return "ies"
}

func decodeStrict(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("must be a single JSON object")
	}
	return nil
}

func decodeProblem(err error) (field, msg string) {
	var ute *json.UnmarshalTypeError
	switch {
	case errors.As(err, &ute):
		f := ute.Field
		return f, "expected " + ute.Type.String() + ", got " + ute.Value
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`), "unknown field for this block type"
	default:
		return "", "is not valid for this block type"
	}
}

// Parse validates one block. prefix names the block in error paths
// (e.g. "blocks[3]"; empty for a standalone block). Problems are added to v;
// the returned block is only meaningful when v gained no new problems.
func Parse(raw json.RawMessage, prefix string, v *httpx.Validator) (model.Block, bool) {
	c := checker{v: v, prefix: prefix}
	var h header
	// The header decode tolerates other fields; the typed decode below is strict.
	if err := json.Unmarshal(raw, &h); err != nil {
		v.Add(prefix, "must be a JSON object")
		return model.Block{}, false
	}

	var (
		typed any
		check func()
	)
	switch model.BlockType(h.Type) {
	case model.BlockText:
		b := &textBlock{}
		typed, check = b, func() { c.checkText(b) }
	case model.BlockList:
		b := &listBlock{}
		typed, check = b, func() { c.checkList(b) }
	case model.BlockStack:
		b := &stackBlock{}
		typed, check = b, func() { c.checkStack(b) }
	case model.BlockDiagram:
		b := &diagramBlock{}
		typed, check = b, func() { c.checkDiagram(b) }
	case model.BlockCode:
		b := &codeBlock{}
		typed, check = b, func() { c.checkCode(b) }
	case model.BlockGallery:
		b := &galleryBlock{}
		typed, check = b, func() { c.checkGallery(b) }
	case model.BlockTimeline:
		b := &timelineBlock{}
		typed, check = b, func() { c.checkTimeline(b) }
	case model.BlockTodo:
		b := &todoBlock{}
		typed, check = b, func() { c.checkTodo(b) }
	default:
		names := make([]string, len(Types))
		for i, t := range Types {
			names[i] = string(t)
		}
		v.Add(c.field("type"), "must be one of: "+strings.Join(names, ", "))
		return model.Block{}, false
	}

	if err := decodeStrict(raw, typed); err != nil {
		f, msg := decodeProblem(err)
		if f == "" {
			f = prefix
		} else {
			f = c.field(f)
		}
		v.Add(f, msg)
		return model.Block{}, false
	}

	c.text("title", h.Title, 1, maxTitle)
	check()

	// Persist only the content: the draft flag lives in its own column and
	// output-only fields (id, position, updated_at) are never stored.
	clean := stripHeader(typed)
	data, err := json.Marshal(clean)
	if err != nil {
		v.Add(prefix, "could not be encoded")
		return model.Block{}, false
	}
	return model.Block{Type: model.BlockType(h.Type), Draft: h.Draft, Data: data}, true
}

// stripHeader zeroes the header's non-content fields so they are not stored.
func stripHeader(b any) any {
	set := func(h *header) { h.Draft, h.ID, h.Position, h.UpdatedAt = false, nil, nil, nil }
	switch t := b.(type) {
	case *textBlock:
		set(&t.header)
	case *listBlock:
		set(&t.header)
	case *stackBlock:
		set(&t.header)
	case *diagramBlock:
		set(&t.header)
	case *codeBlock:
		set(&t.header)
	case *galleryBlock:
		set(&t.header)
	case *timelineBlock:
		set(&t.header)
	case *todoBlock:
		set(&t.header)
	}
	return b
}

// ---- per-type checks -------------------------------------------------------

func (c checker) checkText(b *textBlock) {
	c.count("paragraphs", len(b.Paragraphs), 1, maxParagraphs)
	for i, p := range b.Paragraphs {
		b.Paragraphs[i] = strings.TrimSpace(p)
		c.text(fmt.Sprintf("paragraphs[%d]", i), b.Paragraphs[i], 1, maxText)
	}
}

func (c checker) checkList(b *listBlock) {
	c.count("items", len(b.Items), 1, maxItems)
	for i := range b.Items {
		it := &b.Items[i]
		f := fmt.Sprintf("items[%d]", i)
		if it.pair {
			it.Title, it.Text = strings.TrimSpace(it.Title), strings.TrimSpace(it.Text)
			c.text(f+".title", it.Title, 1, 120)
			c.text(f+".text", it.Text, 1, 1000)
		} else {
			it.Plain = strings.TrimSpace(it.Plain)
			c.text(f, it.Plain, 1, 1000)
		}
	}
}

func (c checker) checkStack(b *stackBlock) {
	c.count("groups", len(b.Groups), 1, 12)
	for i := range b.Groups {
		g := &b.Groups[i]
		f := fmt.Sprintf("groups[%d]", i)
		g.Label = strings.TrimSpace(g.Label)
		c.text(f+".label", g.Label, 1, 60)
		c.count(f+".items", len(g.Items), 1, 30)
		for j := range g.Items {
			g.Items[j] = strings.TrimSpace(g.Items[j])
			c.text(fmt.Sprintf("%s.items[%d]", f, j), g.Items[j], 1, 100)
		}
	}
}

func (c checker) checkCode(b *codeBlock) {
	b.Language = strings.ToLower(strings.TrimSpace(b.Language))
	if !langRe.MatchString(b.Language) {
		c.v.Add(c.field("language"), "must be a short language name such as go, rust or text")
	}
	c.text("code", b.Code, 1, maxCode)
	b.Caption = strings.TrimSpace(b.Caption)
	c.text("caption", b.Caption, 0, 300)
}

// ValidImageSrc allows absolute http(s) URLs and site-relative paths ("/images/a.png").
func ValidImageSrc(s string) bool {
	if s == "" || len(s) > 2048 || strings.ContainsAny(s, " \t\r\n\\") {
		return false
	}
	if strings.HasPrefix(s, "/") {
		return !strings.HasPrefix(s, "//")
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (c checker) checkGallery(b *galleryBlock) {
	c.count("images", len(b.Images), 0, 24)
	for i := range b.Images {
		im := &b.Images[i]
		f := fmt.Sprintf("images[%d]", i)
		im.Src, im.Alt, im.Caption = strings.TrimSpace(im.Src), strings.TrimSpace(im.Alt), strings.TrimSpace(im.Caption)
		if !ValidImageSrc(im.Src) {
			c.v.Add(c.field(f+".src"), "must be an http(s) URL or a site path starting with a single /")
		}
		c.text(f+".alt", im.Alt, 1, 200)
		c.text(f+".caption", im.Caption, 0, 300)
	}
}

func (c checker) checkTimeline(b *timelineBlock) {
	c.count("items", len(b.Items), 1, maxItems)
	for i := range b.Items {
		it := &b.Items[i]
		f := fmt.Sprintf("items[%d]", i)
		it.Date, it.Text = strings.TrimSpace(it.Date), strings.TrimSpace(it.Text)
		c.text(f+".date", it.Date, 1, 40)
		c.text(f+".text", it.Text, 1, 1000)
	}
}

func (c checker) checkTodo(b *todoBlock) {
	b.Hint = strings.TrimSpace(b.Hint)
	c.text("hint", b.Hint, 1, 500)
}

func (c checker) checkDiagram(b *diagramBlock) {
	b.Caption = strings.TrimSpace(b.Caption)
	c.text("caption", b.Caption, 0, 300)
	d := &b.Diagram
	if d.Width < 200 || d.Width > 2000 {
		c.v.Add(c.field("diagram.width"), "must be between 200 and 2000")
	}
	if d.Height < 80 || d.Height > 2000 {
		c.v.Add(c.field("diagram.height"), "must be between 80 and 2000")
	}
	c.count("diagram.nodes", len(d.Nodes), 1, 60)
	c.count("diagram.edges", len(d.Edges), 0, 120)
	c.count("diagram.groups", len(d.Groups), 0, 12)

	// inside reports whether a box fits on the canvas.
	inside := func(f string, x, y, w, h int) {
		if x < 0 || y < 0 || x+w > d.Width || y+h > d.Height {
			c.v.Add(f, fmt.Sprintf("must fit inside the %dx%d canvas", d.Width, d.Height))
		}
	}
	size := func(f string, p *int) {
		if p != nil && (*p < 20 || *p > 800) {
			c.v.Add(f, "must be between 20 and 800")
		}
	}

	ids := map[string]bool{}
	for i := range d.Nodes {
		n := &d.Nodes[i]
		f := fmt.Sprintf("diagram.nodes[%d]", i)
		n.Label, n.Sub = strings.TrimSpace(n.Label), strings.TrimSpace(n.Sub)
		switch {
		case !idRe.MatchString(n.ID):
			c.v.Add(c.field(f+".id"), "must be 1-40 chars of lowercase letters, digits, - or _")
		case ids[n.ID]:
			c.v.Add(c.field(f+".id"), "is used by more than one node")
		}
		ids[n.ID] = true
		c.text(f+".label", n.Label, 1, 60)
		c.text(f+".sub", n.Sub, 0, 80)
		if n.Kind != "" && !nodeKinds[n.Kind] {
			c.v.Add(c.field(f+".kind"), "must be one of: client, service, data, infra")
		}
		size(c.field(f+".w"), n.W)
		size(c.field(f+".h"), n.H)
		w, h := defaultW, defaultH
		if n.W != nil {
			w = *n.W
		}
		if n.H != nil {
			h = *n.H
		}
		inside(c.field(f), n.X, n.Y, w, h)
	}

	gids := map[string]bool{}
	for i := range d.Groups {
		g := &d.Groups[i]
		f := fmt.Sprintf("diagram.groups[%d]", i)
		g.Label = strings.TrimSpace(g.Label)
		if !idRe.MatchString(g.ID) {
			c.v.Add(c.field(f+".id"), "must be 1-40 chars of lowercase letters, digits, - or _")
		} else if gids[g.ID] {
			c.v.Add(c.field(f+".id"), "is used by more than one group")
		}
		gids[g.ID] = true
		c.text(f+".label", g.Label, 1, 60)
		if g.W < 20 || g.H < 20 {
			c.v.Add(c.field(f), "w and h must be at least 20")
		}
		inside(c.field(f), g.X, g.Y, g.W, g.H)
	}

	for i := range d.Edges {
		e := &d.Edges[i]
		f := fmt.Sprintf("diagram.edges[%d]", i)
		e.Label = strings.TrimSpace(e.Label)
		if !ids[e.From] {
			c.v.Add(c.field(f+".from"), "does not match any node id")
		}
		if !ids[e.To] {
			c.v.Add(c.field(f+".to"), "does not match any node id")
		}
		if e.From == e.To && e.From != "" {
			c.v.Add(c.field(f), "from and to must be different nodes")
		}
		c.text(f+".label", e.Label, 0, 30)
	}
}

// ParseAll validates a whole case study. raws are the client-supplied block objects.
func ParseAll(raws []json.RawMessage, v *httpx.Validator) []model.Block {
	if len(raws) > MaxBlocks {
		v.Add("blocks", fmt.Sprintf("must have at most %d blocks", MaxBlocks))
		return nil
	}
	out := make([]model.Block, 0, len(raws))
	for i, raw := range raws {
		if b, ok := Parse(raw, fmt.Sprintf("blocks[%d]", i), v); ok {
			out = append(out, b)
		}
	}
	return out
}
