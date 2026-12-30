// internal/assets/assets.go
// System: renegades-site
// Content-hash cache busting: versioned asset URLs for templates and a file handler that caches only versioned requests.
package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"sync"
)

// hashLen is how many hex digits of the SHA-256 go into ?v=. Ten (40 bits) is
// plenty to tell builds of one file apart.
const hashLen = 10

const (
	// cacheVersioned: a ?v= URL names one exact file content, so it never changes.
	cacheVersioned = "public, max-age=31536000, immutable"
	// cacheUnversioned: plain URLs (CSS url(), links in Markdown) revalidate by ETag.
	cacheUnversioned = "no-cache"
)

// Set is one tree of files served under a URL prefix, with each file's hash.
type Set struct {
	prefix string // e.g. "/static/"
	fsys   fs.FS
	hashes map[string]string // path inside fsys -> short hash
}

// New hashes every file in fsys, to be served under prefix (with trailing
// slash). A tree that does not exist (yet) is an empty set.
func New(prefix string, fsys fs.FS) (*Set, error) {
	s := &Set{prefix: prefix, fsys: fsys, hashes: map[string]string{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		s.hashes[p] = hex.EncodeToString(h.Sum(nil))[:hashLen]
		return nil
	})
	return s, err
}

// Handler serves the set's files (mount it at the set's prefix). Every
// response carries an ETag; a request whose ?v= matches the file's hash may
// be cached for a year, any other request must revalidate.
func (s *Set) Handler() http.Handler {
	files := http.FileServerFS(s.fsys)
	return http.StripPrefix(s.prefix, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, ok := s.hashes[strings.TrimPrefix(r.URL.Path, "/")]; ok {
			w.Header().Set("ETag", `"`+h+`"`)
			if r.URL.Query().Get("v") == h {
				w.Header().Set("Cache-Control", cacheVersioned)
			} else {
				w.Header().Set("Cache-Control", cacheUnversioned)
			}
		}
		files.ServeHTTP(w, r)
	}))
}

// url returns p with ?v=hash when p names a file of this set.
func (s *Set) url(p string) (string, bool) {
	if !strings.HasPrefix(p, s.prefix) {
		return "", false
	}
	h, ok := s.hashes[strings.TrimPrefix(p, s.prefix)]
	if !ok {
		return "", false
	}
	return p + "?v=" + h, true
}

var (
	mu   sync.RWMutex
	sets []*Set
)

// Use makes the sets' files resolvable by URL and Srcset. Call it at start,
// before serving.
func Use(ss ...*Set) {
	mu.Lock()
	defer mu.Unlock()
	sets = append([]*Set(nil), ss...)
}

// URL returns the versioned URL of a site path such as "/static/style.css".
// Paths that are not a known file (other sites, routes, missing files) are
// returned unchanged.
func URL(p string) string {
	if p == "" || strings.Contains(p, "?") {
		return p
	}
	mu.RLock()
	defer mu.RUnlock()
	for _, s := range sets {
		if v, ok := s.url(p); ok {
			return v
		}
	}
	return p
}

// Srcset versions every URL in an <img srcset> value ("a.webp 640w, b.webp 1280w").
func Srcset(srcset string) string {
	if srcset == "" {
		return ""
	}
	parts := strings.Split(srcset, ",")
	for i, part := range parts {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		fields[0] = URL(fields[0])
		parts[i] = strings.Join(fields, " ")
	}
	return strings.Join(parts, ", ")
}
