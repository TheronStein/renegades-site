// internal/content/load.go
// System: renegades-site
// Reads and validates the content/ tree (Markdown with YAML frontmatter, YAML data files) into typed structs.
package content

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // image sizes for content images
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
	"gopkg.in/yaml.v3"
)

// Directories and files inside content/.
const (
	dirPages   = "pages"
	dirPosts   = "posts"
	dirMedia   = "media"
	fileSite   = "data/site.yaml"
	fileHome   = "data/home.yaml"
	fileImages = "data/images.yaml"
	fileRoster = "data/roster.yaml"
)

// dateLayout is how post dates are written: in file names and in `date:`.
const dateLayout = "2006-01-02"

// ReservedSlugs are top-level paths the server routes itself; no page may use them.
var ReservedSlugs = []string{"roster", "news", "static", "media", "healthz"}

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	postNameRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-([a-z0-9]+(?:-[a-z0-9]+)*)\.md$`)
	varRe      = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_]+)\s*\}\}`)
	hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Source is where content is read from.
type Source struct {
	Files  fs.FS               // the content/ tree
	Static fs.FS               // the static/ tree served at /static/ (image checks and sizes)
	Getenv func(string) string // setting overrides from the environment; nil means none
}

// Bundle is everything the content/ tree defines, validated and rendered.
type Bundle struct {
	Site   Site
	Roster Roster // teams and members in roster order
	Pages  []Page // by slug
	Posts  []Post // newest first
}

// pageFront is the frontmatter of content/pages/{slug}.md.
type pageFront struct {
	Title    string  `yaml:"title"`
	Template string  `yaml:"template"`
	Tagline  string  `yaml:"tagline"`
	Summary  string  `yaml:"summary"`
	Hero     Image   `yaml:"hero"`
	Gallery  []Image `yaml:"gallery"`
	Links    []Link  `yaml:"links"`
	Nav      bool    `yaml:"nav"`
	NavOrder int     `yaml:"nav_order"`
	NavTitle string  `yaml:"nav_title"`
	Draft    bool    `yaml:"draft"`
}

// postFront is the frontmatter of content/posts/YYYY-MM-DD-{slug}.md.
type postFront struct {
	Title       string   `yaml:"title"`
	Date        string   `yaml:"date"` // overrides the file name's date
	Summary     string   `yaml:"summary"`
	Cover       Image    `yaml:"cover"`
	Tags        []string `yaml:"tags"`
	Draft       bool     `yaml:"draft"`
	Placeholder bool     `yaml:"placeholder"`
}

// imageKeys are the fields an image map may have. `use` names an image in
// data/images.yaml that the other fields override.
var imageKeys = []string{"use", "src", "alt", "caption", "width", "height"}

// UnmarshalYAML accepts an image written out as a map, a bare name that
// refers to data/images.yaml, or a map with `use: name` plus the fields to
// change. Unknown keys are errors, as everywhere else.
func (i *Image) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		i.ref = n.Value
		return nil
	case yaml.MappingNode:
		for k := 0; k < len(n.Content); k += 2 {
			key, val := n.Content[k], n.Content[k+1]
			switch {
			case key.Value == "use":
				i.ref = val.Value
			case !slices.Contains(imageKeys, key.Value):
				return fmt.Errorf("line %d: field %s not found in image (fields: %s)", key.Line, key.Value, strings.Join(imageKeys, ", "))
			}
		}
		type plain Image
		return n.Decode((*plain)(i))
	}
	return fmt.Errorf("line %d: an image is a name from %s or a map with %s", n.Line, fileImages, strings.Join(imageKeys, ", "))
}

// overlay returns base with every field set in over replacing base's.
func overlay(base, over Image) Image {
	if over.Src != "" {
		base.Src = over.Src
	}
	if over.Alt != "" {
		base.Alt = over.Alt
	}
	if over.Caption != "" {
		base.Caption = over.Caption
	}
	if over.Width != 0 {
		base.Width = over.Width
	}
	if over.Height != 0 {
		base.Height = over.Height
	}
	return base
}

// loader carries the state of one Load: the sources, the image library,
// the setting variables and every error found so far.
type loader struct {
	src    Source
	images map[string]Image
	vars   map[string]string
	errs   []error
}

// fail records an error against a file (and optionally a field).
func (l *loader) fail(file, field string, err error) {
	if field != "" {
		err = fmt.Errorf("%s: %w", field, err)
	}
	l.errs = append(l.errs, fmt.Errorf("%s: %w", file, err))
}

func (l *loader) failf(file, field, format string, args ...any) {
	l.fail(file, field, fmt.Errorf(format, args...))
}

// Reject old credits at import so edits and generated data use the same names.
// Allow possessives and Markdown emphasis without matching longer names.
var creditNames = []struct {
	former *regexp.Regexp
	name   string
}{
	{regexp.MustCompile(`(?i)(?:\b|_)ghoul[\s._-]*slayer(?:\b|_)`), "Al Dente"},
	{regexp.MustCompile(`(?i)(?:\b|_)alex[\s._-]*max(?:\b|_)`), "Lexi Mayfield"},
}

func (l *loader) checkNames(file string, data []byte) {
	for _, credit := range creditNames {
		if credit.former.MatchString(file) {
			l.failf(file, "", "use a file name based on %s", credit.name)
		}
		for _, loc := range credit.former.FindAllIndex(data, -1) {
			line := 1 + bytes.Count(data[:loc[0]], []byte("\n"))
			l.failf(file, "", "line %d: use %s for this credit", line, credit.name)
		}
	}
}

// Load reads the whole content tree. It returns every problem it finds at
// once (errors.Join), each naming its file and field.
func Load(src Source) (*Bundle, error) {
	if src.Getenv == nil {
		src.Getenv = func(string) string { return "" }
	}
	l := &loader{src: src, images: map[string]Image{}}
	b := &Bundle{}

	b.Site = l.site()
	l.vars = map[string]string{"chaoscore_url": b.Site.ChaosCoreURL}
	l.expandSite(&b.Site)
	l.imageLibrary()
	b.Roster = l.roster()
	b.Pages = l.pages()
	b.Posts = l.posts()

	if len(l.errs) > 0 {
		return nil, errors.Join(l.errs...)
	}
	return b, nil
}

// readYAML strictly decodes one YAML data file into v.
func (l *loader) readYAML(file string, v any, required bool) bool {
	data, err := fs.ReadFile(l.src.Files, file)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !required {
			return false
		}
		l.fail(file, "", err)
		return false
	}
	l.checkNames(file, data)
	if err := decodeStrict(data, v); err != nil {
		l.fail(file, "", err)
		return false
	}
	return true
}

// decodeStrict decodes YAML into v, rejecting keys v has no field for.
// An empty document leaves v unchanged.
func decodeStrict(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return errors.New(yamlTypeNames.Replace(err.Error()))
	}
	return nil
}

// yamlTypeNames turns Go type names in yaml errors into what the author knows.
var yamlTypeNames = strings.NewReplacer(
	"yaml: unmarshal errors:\n  ", "",
	"content.pageFront", "page frontmatter",
	"content.postFront", "post frontmatter",
	"content.Roster", "roster",
	"content.Team", "team",
	"content.Member", "member",
	"content.Section", "section",
	"content.Link", "link",
	"content.Fact", "fact",
	"content.NavItem", "nav item",
	"content.Heading", "heading",
	"content.NotFound", "not_found",
	"content.Site", "site settings",
	"content.Home", "home page settings",
)

func (l *loader) site() Site {
	var s Site
	l.readYAML(fileSite, &s, true)
	if strings.TrimSpace(s.Name) == "" {
		l.failf(fileSite, "name", "required")
	}
	if v := l.src.Getenv("CHAOSCORE_URL"); v != "" {
		s.ChaosCoreURL = v
	}
	l.readYAML(fileHome, &s.Home, true)
	return s
}

// expandSite fills {{variables}} in the settings' links and HTML.
func (l *loader) expandSite(s *Site) {
	for i := range s.Nav {
		s.Nav[i].Href = l.expand(fileSite, "nav", s.Nav[i].Href)
	}
	s.FooterNoteHTML = l.expand(fileSite, "footer_note", s.FooterNoteHTML)
	s.PlaceholderNotice = l.expand(fileSite, "placeholder_notice", s.PlaceholderNotice)
	s.DraftNotice = l.expand(fileSite, "draft_notice", s.DraftNotice)
	h := &s.Home
	h.LedeHTML = l.expand(fileHome, "lede", h.LedeHTML)
	l.expandLinks(fileHome, "actions", h.Actions)
	for _, sec := range []struct {
		field string
		s     *Section
	}{{"about", &h.About}, {"roster", &h.Roster}, {"news", &h.News}, {"crest", &h.Crest}} {
		sec.s.LedeHTML = l.expand(fileHome, sec.field+".lede", sec.s.LedeHTML)
		l.expandLinks(fileHome, sec.field+".links", sec.s.Links)
	}
	// Swatch values go into a style attribute, so only plain hex colours pass.
	for i, c := range h.Colors {
		if !hexColorRe.MatchString(c.Value) {
			l.failf(fileHome, fmt.Sprintf("colors[%d].value", i), "%q is not a #rrggbb colour", c.Value)
		}
	}
}

// roster loads data/roster.yaml: every team id and member name unique, every
// member on a known team with a known style, avatars resolved.
func (l *loader) roster() Roster {
	var r Roster
	if !l.readYAML(fileRoster, &r, true) {
		return r
	}
	f := fileRoster
	teams := map[string]bool{}
	for i, t := range r.Teams {
		field := fmt.Sprintf("teams[%d]", i)
		switch {
		case !slugRe.MatchString(t.ID):
			l.failf(f, field+".id", "%q must be lower-case letters, digits and hyphens", t.ID)
		case teams[t.ID]:
			l.failf(f, field+".id", "%q is used twice", t.ID)
		}
		teams[t.ID] = true
		if strings.TrimSpace(t.Name) == "" {
			l.failf(f, field+".name", "required")
		}
	}
	names := map[string]bool{}
	for i := range r.Members {
		m := &r.Members[i]
		field := fmt.Sprintf("members[%d]", i)
		key := strings.ToLower(strings.TrimSpace(m.Name))
		switch {
		case key == "":
			l.failf(f, field+".name", "required")
		case names[key]:
			l.failf(f, field+".name", "%q is listed twice", m.Name)
		}
		names[key] = true
		if !slices.Contains(Styles, m.Style) {
			l.failf(f, field+".style", "%q is not one of %s", m.Style, strings.Join(Styles, ", "))
		}
		if !teams[m.Team] {
			l.failf(f, field+".team", "%q is not the id of a team in teams:", m.Team)
		}
		l.image(f, field+".avatar", &m.Avatar)
	}
	// Keep the leaders in their declared order. Both pages use this order.
	slices.SortStableFunc(r.Members, func(a, b Member) int {
		switch {
		case a.Leader && b.Leader:
			return 0
		case a.Leader:
			return -1
		case b.Leader:
			return 1
		default:
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
	})
	return r
}

// expand replaces {{name}} with the setting of that name; an unknown name is an error.
func (l *loader) expand(file, field, s string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	return varRe.ReplaceAllStringFunc(s, func(m string) string {
		name := varRe.FindStringSubmatch(m)[1]
		v, ok := l.vars[name]
		if !ok {
			l.failf(file, field, "unknown setting {{%s}} (known: %s)", name, strings.Join(sortedKeys(l.vars), ", "))
			return m
		}
		return v
	})
}

func (l *loader) expandLinks(file, field string, links []Link) {
	for i := range links {
		links[i].URL = l.expand(file, field, links[i].URL)
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// imageLibrary loads data/images.yaml: named images any content file can use.
func (l *loader) imageLibrary() {
	var lib map[string]Image
	if !l.readYAML(fileImages, &lib, false) {
		return
	}
	for name, img := range lib {
		field := "images." + name
		if img.ref != "" {
			l.failf(fileImages, field, "must be a map with src, alt, …, not use another name")
			continue
		}
		if img.Src == "" {
			l.failf(fileImages, field+".src", "required")
			continue
		}
		l.checkImage(fileImages, field, &img)
		l.images[name] = img
	}
}

// image resolves a named image and checks the file behind it.
func (l *loader) image(file, field string, img *Image) {
	if img.ref != "" {
		named, ok := l.images[img.ref]
		if !ok {
			l.failf(file, field, "no image named %q in %s", img.ref, fileImages)
			return
		}
		over := *img
		*img = overlay(named, over)
		if over.Src != "" && over.Src != named.Src {
			l.checkImage(file, field, img)
		}
		return
	}
	if img.Src == "" {
		if img.Alt != "" || img.Caption != "" {
			l.failf(file, field+".src", "required")
		}
		return
	}
	l.checkImage(file, field, img)
}

// checkImage makes sure a /static/ or /media/ image exists and fills in its
// pixel size when the content left it out.
func (l *loader) checkImage(file, field string, img *Image) {
	var fsys fs.FS
	var name string
	switch {
	case strings.HasPrefix(img.Src, "/static/") && l.src.Static != nil:
		fsys, name = l.src.Static, strings.TrimPrefix(img.Src, "/static/")
	case strings.HasPrefix(img.Src, "/media/"):
		fsys, name = l.src.Files, dirMedia+"/"+strings.TrimPrefix(img.Src, "/media/")
	case strings.HasPrefix(img.Src, "https://") || strings.HasPrefix(img.Src, "http://"):
		if img.Width == 0 || img.Height == 0 {
			l.failf(file, field, "width and height are required for an image on another site")
		}
		return
	case strings.HasPrefix(img.Src, "/static/"):
		return // no static tree to check against
	default:
		l.failf(file, field+".src", "%q must start with /static/ or /media/ (or be a full URL)", img.Src)
		return
	}
	f, err := fsys.Open(name)
	if err != nil {
		l.failf(file, field+".src", "%s: no such file", img.Src)
		return
	}
	defer f.Close()
	if img.Width != 0 && img.Height != 0 {
		return
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		l.failf(file, field, "cannot read the size of %s (%v): give width and height", img.Src, err)
		return
	}
	img.Width, img.Height = cfg.Width, cfg.Height
}

// splitFrontmatter separates the leading `---` YAML block from the Markdown body.
func splitFrontmatter(data []byte) (front, body []byte, err error) {
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return nil, nil, errors.New("must start with a --- line opening the frontmatter")
	}
	rest := data[len("---\n"):]
	if bytes.HasPrefix(rest, []byte("---\n")) || bytes.Equal(rest, []byte("---")) {
		return nil, bytes.TrimPrefix(bytes.TrimPrefix(rest, []byte("---")), []byte("\n")), nil
	}
	end := bytes.Index(rest, []byte("\n---\n"))
	if end < 0 {
		if bytes.HasSuffix(rest, []byte("\n---")) {
			return rest[:len(rest)-len("\n---")], nil, nil
		}
		return nil, nil, errors.New("frontmatter has no closing --- line")
	}
	return rest[:end+1], rest[end+len("\n---\n"):], nil
}

// markdownFiles lists the .md files of a content directory, sorted. Anything
// else in it (except dotfiles) is an error, so a misnamed file is not silently skipped.
func (l *loader) markdownFiles(dir string) []string {
	entries, err := fs.ReadDir(l.src.Files, dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			l.fail(dir, "", err)
		}
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, "."):
		case e.IsDir() || path.Ext(name) != ".md":
			l.failf(dir+"/"+name, "", "only .md files belong in %s/", dir)
		default:
			out = append(out, dir+"/"+name)
		}
	}
	return out
}

// readMarkdown splits and strictly decodes one Markdown file's frontmatter
// into front, and renders its body.
func (l *loader) readMarkdown(file string, front any) (bodyHTML string, ok bool) {
	data, err := fs.ReadFile(l.src.Files, file)
	if err != nil {
		l.fail(file, "", err)
		return "", false
	}
	l.checkNames(file, data)
	fm, body, err := splitFrontmatter(data)
	if err != nil {
		l.fail(file, "", err)
		return "", false
	}
	if err := decodeStrict(fm, front); err != nil {
		l.fail(file, "", err)
		return "", false
	}
	html, err := renderMarkdown([]byte(l.expand(file, "body", string(body))))
	if err != nil {
		l.fail(file, "body", err)
		return "", false
	}
	return html, true
}

func (l *loader) pages() []Page {
	var out []Page
	for _, file := range l.markdownFiles(dirPages) {
		slug := strings.TrimSuffix(path.Base(file), ".md")
		if !slugRe.MatchString(slug) {
			l.failf(file, "", "file name must be the page slug: lower-case letters, digits and hyphens")
			continue
		}
		if slices.Contains(ReservedSlugs, slug) {
			l.failf(file, "", "/%s is a route of the site itself; pick another file name", slug)
			continue
		}
		var f pageFront
		body, ok := l.readMarkdown(file, &f)
		if !ok {
			continue
		}
		p := Page{
			Slug: slug, Title: f.Title, Template: f.Template, Tagline: f.Tagline, Summary: f.Summary,
			Hero: f.Hero, BodyHTML: body, Gallery: f.Gallery, Links: f.Links,
			ShowInNav: f.Nav, NavOrder: f.NavOrder, NavTitle: f.NavTitle, Draft: f.Draft,
		}
		l.checkPage(file, &p)
		out = append(out, p)
	}
	return out
}

func (l *loader) checkPage(file string, p *Page) {
	if strings.TrimSpace(p.Title) == "" {
		l.failf(file, "title", "required")
	}
	switch {
	case p.Template == "":
		l.failf(file, "template", "required (one of %s)", strings.Join(Templates, ", "))
	case !slices.Contains(Templates, p.Template):
		l.failf(file, "template", "%q is not one of %s", p.Template, strings.Join(Templates, ", "))
	}
	l.image(file, "hero", &p.Hero)
	for i := range p.Gallery {
		l.image(file, fmt.Sprintf("gallery[%d]", i), &p.Gallery[i])
	}
	l.expandLinks(file, "links", p.Links)
}

func (l *loader) posts() []Post {
	var out []Post
	seen := map[string]string{}
	for _, file := range l.markdownFiles(dirPosts) {
		m := postNameRe.FindStringSubmatch(path.Base(file))
		if m == nil {
			l.failf(file, "", "file name must be YYYY-MM-DD-slug.md (slug: lower-case letters, digits and hyphens)")
			continue
		}
		date, err := time.Parse(dateLayout, m[1])
		if err != nil {
			l.failf(file, "", "file name date: %v", err)
			continue
		}
		slug := m[2]
		if other, dup := seen[slug]; dup {
			l.failf(file, "", "slug %q is also used by %s", slug, other)
			continue
		}
		seen[slug] = file
		var f postFront
		body, ok := l.readMarkdown(file, &f)
		if !ok {
			continue
		}
		if f.Date != "" {
			if date, err = time.Parse(dateLayout, f.Date); err != nil {
				l.failf(file, "date", "%q is not a YYYY-MM-DD date", f.Date)
				continue
			}
		}
		if strings.TrimSpace(f.Title) == "" {
			l.failf(file, "title", "required")
		}
		p := Post{
			Slug: slug, Title: f.Title, Date: date, Summary: f.Summary, Cover: f.Cover,
			Tags: f.Tags, BodyHTML: body, Draft: f.Draft, Placeholder: f.Placeholder,
		}
		l.image(file, "cover", &p.Cover)
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	return out
}
