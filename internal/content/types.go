// internal/content/types.go
// System: renegades-site
// Content types the views render. Loaded from content/ (Markdown + YAML) through the content database.
package content

import "time"

// Page templates: Page.Template picks the layout at /{slug}.
const (
	TemplateArticle = "article" // long-form text
	TemplateInfo    = "info"    // short info/about page with an optional picture
	TemplateGallery = "gallery" // image grid
)

// Templates lists the valid Page.Template values.
var Templates = []string{TemplateArticle, TemplateInfo, TemplateGallery}

// Image is a picture under /static/ or /media/. Width and Height are its pixel
// size, so the browser can reserve space before it loads; the loader reads
// them from the file when the content leaves them out. In content files an
// image is either written out or named by its key in data/images.yaml.
type Image struct {
	Src     string `yaml:"src" json:"src"`
	Alt     string `yaml:"alt" json:"alt"`
	Caption string `yaml:"caption" json:"caption,omitempty"`
	Width   int    `yaml:"width" json:"width"`
	Height  int    `yaml:"height" json:"height"`

	ref string // name in data/images.yaml, resolved by the loader
}

// Link is a labelled URL. A URL starting with "/" stays on this site.
type Link struct {
	Label string `yaml:"label" json:"label"`
	URL   string `yaml:"url" json:"url"`
}

// Fact is one label/value pair in a spec sheet or readout.
type Fact struct {
	Label string `yaml:"label" json:"label"`
	Value string `yaml:"value" json:"value"`
}

// Page is a page at /{slug}, from content/pages/{slug}.md.
type Page struct {
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	Template  string  `json:"template"` // one of the Template* constants
	Tagline   string  `json:"tagline"`  // one line under the title
	Summary   string  `json:"summary"`  // plain text: cards, meta description, lede
	Hero      Image   `json:"hero"`
	BodyHTML  string  `json:"-"` // rendered Markdown body; trusted (author-written)
	Gallery   []Image `json:"gallery"`
	Links     []Link  `json:"links"`
	ShowInNav bool    `json:"nav"`
	NavOrder  int     `json:"nav_order"`
	NavTitle  string  `json:"nav_title"` // optional shorter nav label
	Draft     bool    `json:"draft"`
}

// NavLabel is the page's label in the nav.
func (p Page) NavLabel() string {
	if p.NavTitle != "" {
		return p.NavTitle
	}
	return p.Title
}

// Post is a news post at /news/{slug}, from content/posts/YYYY-MM-DD-{slug}.md.
type Post struct {
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	Date        time.Time `json:"date"`
	Summary     string    `json:"summary"`
	Cover       Image     `json:"cover"`
	Tags        []string  `json:"tags"`
	BodyHTML    string    `json:"-"` // rendered Markdown body; trusted (author-written)
	Draft       bool      `json:"draft"`
	Placeholder bool      `json:"placeholder"` // sample content, labelled as such on the page
}

// NavItem is one header link.
type NavItem struct {
	Label string `yaml:"label" json:"label"`
	Href  string `yaml:"href" json:"href"`
	Order int    `yaml:"order" json:"order"`
}

// A member's style selects the position icon on the roster.
const (
	StyleRunner     = "runner"     // takes the flag
	StyleFragger    = "fragger"    // wins fights
	StyleAnchor     = "anchor"     // holds the base
	StyleDefense    = "defense"    // defends
	StyleOffense    = "offense"    // attacks
	StyleFlex       = "flex"       // plays any part
	StyleAggressive = "aggressive" // defends by pushing out
)

// Styles lists the valid Member.Style values.
var Styles = []string{StyleRunner, StyleFragger, StyleAnchor, StyleDefense, StyleOffense, StyleFlex, StyleAggressive}

// Team is one squad of the clan (content/data/roster.yaml, `teams:`), in
// the order the roster page shows them.
type Team struct {
	ID      string   `yaml:"id" json:"id"`     // what members name in `team:`
	Name    string   `yaml:"name" json:"name"` // e.g. "First team"
	Note    string   `yaml:"note" json:"note"` // one line under the name
	Members []Member `yaml:"-" json:"-"`       // filled by Repo.Roster
}

// Member is one player on the roster (content/data/roster.yaml, `members:`),
// in roster order.
type Member struct {
	Name   string `yaml:"name" json:"name"`
	Style  string `yaml:"style" json:"style"`   // one of Styles: the role icon
	Team   string `yaml:"team" json:"team"`     // the id of a team
	Leader bool   `yaml:"leader" json:"leader"` // one of the clan's leaders
	Avatar Image  `yaml:"avatar" json:"avatar"` // optional picture; the initial is drawn otherwise
}

// Roster is content/data/roster.yaml.
type Roster struct {
	Teams   []Team   `yaml:"teams" json:"teams"`
	Members []Member `yaml:"members" json:"members"`
}

// Section is the heading of a home page section, with optional buttons.
type Section struct {
	Kicker   string `yaml:"kicker" json:"kicker"`
	Title    string `yaml:"title" json:"title"`
	LedeHTML string `yaml:"lede" json:"lede"` // HTML: may contain <strong> and links
	Links    []Link `yaml:"links" json:"links"`
}

// Home is the text of the home page (content/data/home.yaml).
type Home struct {
	Eyebrow  string  `yaml:"eyebrow" json:"eyebrow"`
	Title    string  `yaml:"title" json:"title"` // the big wordmark
	LedeHTML string  `yaml:"lede" json:"lede"`   // may contain <strong>
	Actions  []Link  `yaml:"actions" json:"actions"`
	Readouts []Fact  `yaml:"readouts" json:"readouts"`
	Band     string  `yaml:"band" json:"band"`     // repeated along the torn banner under the hero
	About    Section `yaml:"about" json:"about"`   // who they are
	Colors   []Fact  `yaml:"colors" json:"colors"` // swatches beside About: label and #rrggbb value
	Roster   Section `yaml:"roster" json:"roster"` // the roster strip
	News     Section `yaml:"news" json:"news"`
	Crest    Section `yaml:"crest" json:"crest"` // where the crest comes from
}

// Heading is the title band of an index page (/roster, /news).
type Heading struct {
	Number      string `yaml:"number" json:"number"` // small code before the kicker, e.g. "01"
	Kicker      string `yaml:"kicker" json:"kicker"`
	Title       string `yaml:"title" json:"title"`
	Lede        string `yaml:"lede" json:"lede"`
	Description string `yaml:"description" json:"description"` // meta description
}

// NotFound is the text of the 404 page.
type NotFound struct {
	Kicker      string `yaml:"kicker" json:"kicker"`
	Title       string `yaml:"title" json:"title"`
	Text        string `yaml:"text" json:"text"`
	Button      string `yaml:"button" json:"button"`
	Description string `yaml:"description" json:"description"`
}

// Site holds site-wide settings (content/data/site.yaml) and the home page text.
type Site struct {
	Name              string    `yaml:"name" json:"name"`
	Tagline           string    `yaml:"tagline" json:"tagline"`
	Description       string    `yaml:"description" json:"description"`
	CrestAlt          string    `yaml:"crest_alt" json:"crest_alt"`         // alt text of the crest where it is content, not decoration
	ChaosCoreURL      string    `yaml:"chaoscore_url" json:"chaoscore_url"` // the ChaosCore site; {{chaoscore_url}} in content; CHAOSCORE_URL overrides
	Nav               []NavItem `yaml:"nav" json:"nav"`                     // fixed entries; pages with nav: true are added
	FooterNoteHTML    string    `yaml:"footer_note" json:"footer_note"`
	Roster            Heading   `yaml:"roster" json:"roster"`
	News              Heading   `yaml:"news" json:"news"`
	NotFound          NotFound  `yaml:"not_found" json:"not_found"`
	PlaceholderNotice string    `yaml:"placeholder_notice" json:"placeholder_notice"` // HTML, shown on placeholder posts
	DraftNotice       string    `yaml:"draft_notice" json:"draft_notice"`             // HTML, shown on drafts (only visible with SHOW_DRAFTS=1)
	Home              Home      `yaml:"-" json:"home"`                                // from data/home.yaml
}
