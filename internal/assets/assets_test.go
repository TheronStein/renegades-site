// internal/assets/assets_test.go
// System: renegades-site
// Tests for asset URL versioning and the cache headers of versioned and plain requests.
package assets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testSet(t *testing.T, css string) *Set {
	t.Helper()
	s, err := New("/static/", fstest.MapFS{
		"style.css":    {Data: []byte(css)},
		"img/a.webp":   {Data: []byte("a")},
		"img/a-2.webp": {Data: []byte("a2")},
	})
	if err != nil {
		t.Fatal(err)
	}
	Use(s)
	return s
}

func TestURL(t *testing.T) {
	testSet(t, "body{}")
	v := URL("/static/style.css")
	if !strings.HasPrefix(v, "/static/style.css?v=") || len(v) != len("/static/style.css?v=")+hashLen {
		t.Fatalf("URL = %q", v)
	}
	for _, p := range []string{"/static/missing.css", "/projects", "https://example.com/x.css", "", "/static/style.css?v=x"} {
		if got := URL(p); got != p {
			t.Errorf("URL(%q) = %q, want unchanged", p, got)
		}
	}
	// A changed file gets a new URL.
	testSet(t, "body{color:red}")
	if URL("/static/style.css") == v {
		t.Fatal("hash did not change with the content")
	}
}

func TestSrcset(t *testing.T) {
	testSet(t, "")
	got := Srcset("/static/img/a.webp 640w, /static/img/a-2.webp 1280w")
	want := URL("/static/img/a.webp") + " 640w, " + URL("/static/img/a-2.webp") + " 1280w"
	if got != want {
		t.Fatalf("Srcset = %q, want %q", got, want)
	}
}

func TestHandlerCacheHeaders(t *testing.T) {
	s := testSet(t, "body{}")
	h := s.Handler()
	get := func(target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec
	}
	if rec := get(URL("/static/style.css")); rec.Header().Get("Cache-Control") != cacheVersioned || rec.Code != 200 {
		t.Errorf("versioned: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	for _, target := range []string{"/static/style.css", "/static/style.css?v=stale"} {
		rec := get(target)
		if rec.Header().Get("Cache-Control") != cacheUnversioned || rec.Header().Get("ETag") == "" {
			t.Errorf("%s: Cache-Control %q ETag %q", target, rec.Header().Get("Cache-Control"), rec.Header().Get("ETag"))
		}
	}
	// Revalidation with the ETag answers 304.
	req := httptest.NewRequest(http.MethodGet, "/static/style.css", nil)
	req.Header.Set("If-None-Match", get("/static/style.css").Header().Get("ETag"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: %d, want 304", rec.Code)
	}
}
