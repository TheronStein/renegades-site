<!-- content/README.md -->
<!-- System: renegades-site -->
<!-- How to write and edit the Renegades website's content: roster, pages, posts, settings, images. -->

# Writing the Renegades website

Everything a visitor reads lives in this folder, as Markdown and YAML files.
These files are the only source of truth. The server reads them at every start
and builds a SQLite database from them (`data/content.db`). The database is a
derived index: never edit it, delete it whenever you like, it is rebuilt.

Use **Al Dente** and **Lexi Mayfield** for all credits, including historical
releases and imported map lists. The importer flags retired names in YAML,
pages and posts, including drafts. Run `go test ./...` before publishing to
check templates, captions and generator scripts too. Check artwork and audio
when preparing new media.

```
content/
├── data/
│   ├── site.yaml     site name, nav, footer, index page headings, 404 text, notices, chaoscore_url
│   ├── home.yaml     home page text
│   ├── roster.yaml   clan members and position icons
│   └── images.yaml   named images that pages and posts can share
├── pages/            one file per page: pages/{slug}.md  -> /{slug}
├── posts/            one file per news post: posts/YYYY-MM-DD-{slug}.md -> /news/{slug}
└── media/            your own pictures, served at /media/... (create it when needed)
```

## Daily use

```bash
site-dev                                  # live preview on http://127.0.0.1:8192; saving a file reloads the browser
go run . new post "Scrim night"           # writes posts/2026-12-19-scrim-night.md
go run . new page "Rules" --template info # writes pages/rules.md
go run . import                           # check every file; exits non-zero and lists every error
```

New files start with `draft: true`: they are hidden on the site until you remove
that line. To see drafts while writing, run with `SHOW_DRAFTS=1`
(`SHOW_DRAFTS=1 site-dev`); a draft then shows a "Draft" notice at the top.

Mistakes are loud on purpose. A misspelt key, a missing title or an image that
does not exist stops the import (and the server start) with a message naming
the file and the field, for example:

```
pages/rules.md: line 4: field colour not found in type page frontmatter
posts/2026-12-19-hello.md: title: required
data/roster.yaml: members[4].style: "sniper" is not one of runner, fragger, anchor, defense, offense, flex, aggressive
```

## Writing for the clan

Renegades is a Doom clan. Publish confirmed members, news and clan artwork here.
Keep Career, season results from the game and fictional lineups on the Arena site.
The history page and sample posts stay in drafts until there is material to publish.

## The roster

Use one team in `data/roster.yaml`. Set `leader: true` for RoSKing and BEAST3
in that order. The importer puts them first, then sorts everyone else
alphabetically on the home page and `/roster`. Each badge pairs a member image
or initial with a position icon. Only the two leaders get the Leader label.
The loader rejects position titles and duties.

```yaml
teams:
  - {id: renegades, name: Renegades}
members:
  - {name: RoSKing, style: runner, team: renegades, leader: true}
  - {name: BEAST3, style: fragger, team: renegades, leader: true}
  - {name: Acc, style: anchor, team: renegades}
```

An optional `avatar` field takes a named image from `data/images.yaml`.

`style` is one of `runner` (flag), `fragger` (crosshair), `anchor` (tower),
`defense` (shield), `offense` (chevrons), `flex` (star) or `aggressive`
(bolt). Names must be unique (case does not matter) and every `team:` must be
an `id` from `teams:`. Square avatars around 256 pixels work best.

## File format

A page or post is YAML frontmatter between two `---` lines, then the body in
Markdown:

```markdown
---
title: Rules
template: info
summary: One sentence for cards and search engines.
---

The body, in **Markdown**.
```

YAML tips: put text in quotes when it contains `: ` (a colon and a space) or
starts with a special character such as `{`, `[`, `*`, `&`, `#` or a quote:
`title: "Placeholder: a short update"`.

### Markdown body

GitHub-flavoured Markdown: headings, **bold**, *italic*, links, lists, tables,
`code`, fenced code blocks, `***` for a rule. Headings get ids automatically
(`## The early days` → `id="the-early-days"`), so you can link to
`/history#the-early-days`. Straight quotes and apostrophes become typographic
ones (`it's` → `it’s`), `--` becomes an en dash and `...` an ellipsis.

Raw HTML is allowed in the body (only you write these files, so it is trusted
as-is). Use it for what Markdown cannot say, such as a quote with its source or
a picture with a caption:

```html
<blockquote><p>The quote.</p><cite>Who said it</cite></blockquote>

<figure><img src="/media/picture.webp" alt="What it shows." width="1200" height="675" loading="lazy"><figcaption>Caption</figcaption></figure>
```

Leave a blank line before and after an HTML block. A link to a file rather than
a page (`/static/...`, `/media/...`) needs `hx-boost="false"` in raw HTML, or
the site tries to load it as a page; `links:` buttons do this for you.

### Settings in text: `{{chaoscore_url}}`

Write `{{chaoscore_url}}` wherever you link to the ChaosCore site (in a body,
a link `url:`, the nav, the footer or `home.yaml`; in quotes in YAML:
`url: "{{chaoscore_url}}"`). It is replaced by `chaoscore_url` from
`data/site.yaml`, or by the `CHAOSCORE_URL` environment variable when that is
set. **Before deploying, change `chaoscore_url` (or set `CHAOSCORE_URL`) to the
real domain**: it currently points at the local preview, `http://127.0.0.1:8290`.

## Pages: `pages/{slug}.md`

The file name is the address: `pages/crest.md` → `/crest`. Use lower-case
letters, digits and hyphens. `roster`, `news`, `static`, `media` and `healthz`
are taken by the site itself.

| Field | Required | Meaning |
|-------|----------|---------|
| `title` | yes | Page title |
| `template` | yes | Layout: `article`, `info` or `gallery` (below) |
| `tagline` | | One line above the title (the kicker) |
| `summary` | | Plain text: the lede and the search-engine description |
| `hero` | | The main image (see Images) |
| `gallery` | | List of images |
| `links` | | Buttons: list of `{label, url}`; the first is the bright one. A `url` starting with `/` stays on this site |
| `nav` | | `true` puts the page in the header and footer nav |
| `nav_order` | | Position in the nav: Roster is 10, News is 30 (History 20, Crest 40) |
| `nav_title` | | Shorter label for the nav (default: `title`) |
| `draft` | | `true` hides the page (shown with `SHOW_DRAFTS=1`) |

- `template: article`: a title band (over `hero` when it has one), `summary`
  as the lede, the body, the `links` buttons. Example: `pages/crest.md`.
- `template: info`: a title band, the text beside the `hero` picture, `links`
  buttons. Example: `pages/crest.md`.
- `template: gallery`: a title band with `tagline` and `summary`, an optional
  body, then every image in `gallery`.

## Posts: `posts/YYYY-MM-DD-{slug}.md`

The file name gives the date and the address:
`posts/2026-12-19-scrim-night.md` → `/news/scrim-night`, dated
19 December 2026. The newest posts are listed first on `/news`; the two newest
are on the home page.

| Field | Required | Meaning |
|-------|----------|---------|
| `title` | yes | Post title |
| `date` | | `YYYY-MM-DD`; overrides the date in the file name |
| `summary` | | Plain text: the lede, cards and the search-engine description |
| `cover` | | Image for the card and the title band (the crest is drawn when there is none) |
| `tags` | | List of words, e.g. `[Scrims, Roster]` |
| `draft` | | `true` hides the post |
| `placeholder` | | `true` marks sample content: the post shows the notice from `site.yaml`, and the `Placeholder` tag is drawn as a warning |

## Images

An image field (`hero`, `cover`, `gallery` entries, a member's `avatar`) is
either a **name** from `data/images.yaml` or written out in full:

```yaml
hero: crest                  # a name from data/images.yaml

hero:                        # or in full
  src: /media/lan-2026.webp
  alt: What the picture shows, for people who cannot see it.
  caption: LAN 2026          # optional caption bar

hero:                        # or a named image with some fields changed
  use: crest
  caption: The Renegades crest
```

- `src` starts with `/static/` (the site's own art in `static/img/`) or
  `/media/` (your pictures: put the file in `content/media/`, e.g.
  `content/media/lan-2026.webp` → `/media/lan-2026.webp`).
- `width` and `height` are read from the file (PNG, JPEG, GIF, WebP). Give them
  yourself only for SVGs or pictures on another site (`https://...`).
- A missing file is an error.
- Use WebP or JPEG around 1200 pixels wide for photos and screenshots.

The crest files in `static/img/` are made from `art/renegades-crest.png` by
`tools/build_assets.py` (see the main README).

## Settings: `data/site.yaml` and `data/home.yaml`

`site.yaml`: `name`, `tagline`, `description` (search engines, the home page),
`crest_alt` (the crest's alt text on the home page), `chaoscore_url`, `nav`
(fixed entries `{label, href, order}`; pages with `nav: true` join them),
`footer_note` (HTML), the title bands of `/roster` and `/news` (`roster:` /
`news:` with `number`, `kicker`, `title`, `lede`, `description`), the 404 page
(`not_found:` with `kicker`, `title`, `text`, `button`, `description`),
`placeholder_notice` and `draft_notice` (HTML).

`home.yaml`: `eyebrow`, `title` (the wordmark’s accessible name), `lede` (HTML), `actions`
(buttons), `readouts` (the label/value row), `band` (the text along the torn
banner), `colors` (the swatches: `{label, value}` with a `#rrggbb` value), and
one block per section (`about`, `roster`, `news`, `crest`) with
`kicker`, `title`, `lede` (HTML) and optional `links`. The roster
strip and news cards come from `roster.yaml` and the posts.

Each file is checked as strictly as the pages: unknown keys are errors.
