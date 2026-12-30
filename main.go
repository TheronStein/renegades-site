// main.go
// System: renegades-site
// Renegades website: builds the content database from content/ at start and serves the pages; `import` and `new` CLI commands.
package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/a-h/templ"

	"renegades-site/internal/assets"
	"renegades-site/internal/content"
	"renegades-site/views"
)

//go:embed static
var staticFiles embed.FS

// The content/ tree (Markdown + YAML), embedded so the binary is the whole
// site. CONTENT_DIR reads it from disk instead.
//
//go:embed content
var contentFiles embed.FS

const (
	// defaultAddr is used when ADDR is unset. Each site has its own port.
	defaultAddr = "127.0.0.1:8092"
	// defaultDataDir holds content.db (derived, rebuilt at every start) when DATA_DIR is unset.
	defaultDataDir = "data"
	// defaultContentDir is where `new` writes when CONTENT_DIR is unset.
	defaultContentDir = "content"
	// homePosts is how many news posts the home page shows.
	homePosts = 2
)

const usage = `usage:
  renegades-site [serve]                 build the content database, then serve
  renegades-site import                  build and validate the content database, then exit
  renegades-site new post "Title"        write content/posts/YYYY-MM-DD-title.md (a draft)
  renegades-site new page "Title" [--template article|info|gallery]
                                         write content/pages/title.md (a draft; default template: article)

environment:
  ADDR           listen address (default 127.0.0.1:8092)
  CONTENT_DIR    read content from this directory instead of the embedded copy
  DATA_DIR       where content.db is built (default ./data)
  SHOW_DRAFTS    1 = show pages and posts marked draft
  CHAOSCORE_URL  overrides chaoscore_url from content/data/site.yaml
`

func main() {
	log.SetFlags(0)
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "import":
		err = importContent()
	case "new":
		err = newFile(args)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// sources returns the content and static trees, and a name for the content
// tree to show in messages.
func sources() (content.Source, string, error) {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return content.Source{}, "", err
	}
	src := content.Source{Static: static, Getenv: os.Getenv}
	if dir := os.Getenv("CONTENT_DIR"); dir != "" {
		src.Files = os.DirFS(dir)
		return src, dir, nil
	}
	src.Files, err = fs.Sub(contentFiles, "content")
	return src, "content (embedded)", err
}

// build loads content/ and writes the content database. It returns the database path.
func build() (string, content.Source, *content.Bundle, error) {
	src, name, err := sources()
	if err != nil {
		return "", src, nil, err
	}
	b, err := content.Load(src)
	if err != nil {
		return "", src, nil, fmt.Errorf("%s has errors:\n%s", name, indent(err.Error()))
	}
	path := filepath.Join(getenv("DATA_DIR", defaultDataDir), "content.db")
	if err := content.Build(path, b); err != nil {
		return "", src, nil, err
	}
	return path, src, b, nil
}

func indent(s string) string { return "  " + strings.ReplaceAll(s, "\n", "\n  ") }

func importContent() error {
	path, _, b, err := build()
	if err != nil {
		return err
	}
	fmt.Printf("%s: %s\n", path, b.Summary())
	return nil
}

func newFile(args []string) error {
	var kind, title string
	template := content.TemplateArticle
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--template" && i+1 < len(args):
			template = args[i+1]
			i++
		case strings.HasPrefix(a, "--template="):
			template = strings.TrimPrefix(a, "--template=")
		case kind == "":
			kind = a
		case title == "":
			title = a
		default:
			return fmt.Errorf("unexpected argument %q\n\n%s", a, usage)
		}
	}
	dir := getenv("CONTENT_DIR", defaultContentDir)
	var path string
	var err error
	switch {
	case title == "":
		return errors.New(usage)
	case kind == "post":
		path, err = content.NewPost(dir, title, time.Now())
	case kind == "page":
		path, err = content.NewPage(dir, title, template)
	default:
		return fmt.Errorf("new %q: want post or page\n\n%s", kind, usage)
	}
	if err != nil {
		return err
	}
	fmt.Println("wrote", path)
	return nil
}

// server holds what the handlers need.
type server struct {
	repo *content.Repo
}

// shell gathers the site settings and nav every page needs.
func (s *server) shell() (views.Shell, error) {
	site, err := s.repo.Site()
	if err != nil {
		return views.Shell{}, err
	}
	nav, err := s.repo.Nav(site)
	return views.Shell{Site: site, Nav: nav}, err
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	templ.Handler(c, templ.WithStatus(status)).ServeHTTP(w, r)
}

// page wraps a handler that builds a component from the shell, turning
// database errors into a 500 and a nil component into the 404 page.
func (s *server) page(build func(r *http.Request, sh views.Shell) (templ.Component, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sh, err := s.shell()
		var c templ.Component
		if err == nil {
			c, err = build(r, sh)
		}
		switch {
		case err != nil:
			log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		case c == nil:
			render(w, r, http.StatusNotFound, views.NotFound(sh))
		default:
			render(w, r, http.StatusOK, c)
		}
	}
}

func serve() error {
	dbPath, src, b, err := build()
	if err != nil {
		return err
	}
	repo, err := content.OpenRepo(dbPath, os.Getenv("SHOW_DRAFTS") == "1")
	if err != nil {
		return err
	}
	defer repo.Close()
	s := &server{repo: repo}

	// Templates link files as /static/...?v=<content hash> (and /media/...);
	// those cache for a year, plain URLs revalidate (see internal/assets).
	staticSet, err := assets.New("/static/", src.Static)
	if err != nil {
		return err
	}
	media, err := fs.Sub(src.Files, "media")
	if err != nil {
		return err
	}
	mediaSet, err := assets.New("/media/", media)
	if err != nil {
		return err
	}
	assets.Use(staticSet, mediaSet)

	mux := http.NewServeMux()
	mux.Handle("GET /static/", staticSet.Handler())
	mux.Handle("GET /media/", mediaSet.Handler())
	mux.HandleFunc("GET /{$}", s.page(func(_ *http.Request, sh views.Shell) (templ.Component, error) {
		members, err := repo.Members()
		if err != nil {
			return nil, err
		}
		news, err := repo.LatestPosts(homePosts)
		return views.Home(sh, members, news), err
	}))
	mux.HandleFunc("GET /roster", s.page(func(_ *http.Request, sh views.Shell) (templ.Component, error) {
		teams, err := repo.Roster()
		return views.Roster(sh, teams), err
	}))
	mux.HandleFunc("GET /news", s.page(func(_ *http.Request, sh views.Shell) (templ.Component, error) {
		posts, err := repo.Posts()
		return views.News(sh, posts), err
	}))
	mux.HandleFunc("GET /news/{slug}", s.page(func(r *http.Request, sh views.Shell) (templ.Component, error) {
		p, ok, err := repo.Post(r.PathValue("slug"))
		if err != nil || !ok {
			return nil, err
		}
		return views.PostView(sh, p), nil
	}))
	// Pages (articles, info, galleries) live at the top level; the
	// literal routes above win (content.ReservedSlugs).
	mux.HandleFunc("GET /{slug}", s.page(func(r *http.Request, sh views.Shell) (templ.Component, error) {
		p, ok, err := repo.Page(r.PathValue("slug"))
		if err != nil || !ok {
			return nil, err
		}
		return views.PageView(sh, p), nil
	}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", s.page(func(*http.Request, views.Shell) (templ.Component, error) { return nil, nil }))

	addr := getenv("ADDR", defaultAddr)
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Renegades website on http://%s (%s: %s)", addr, dbPath, b.Summary())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
