// views/helpers.go
// System: renegades-site
// Small Go helpers for the templ views: URLs, dates, numbers, the crest srcset, member initials.
package views

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/a-h/templ"

	"renegades-site/internal/assets"
	"renegades-site/internal/content"
)

func itoa(n int) string { return strconv.Itoa(n) }

// pageURL is where a page is served.
func pageURL(p content.Page) templ.SafeURL { return templ.SafeURL("/" + p.Slug) }

// postURL is where a post is served.
func postURL(p content.Post) templ.SafeURL { return templ.SafeURL("/news/" + p.Slug) }

func isoDate(t time.Time) string  { return t.Format("2006-01-02") }
func longDate(t time.Time) string { return t.Format("2 January 2006") }

// crestSrcset lists the crest WebPs built by tools/build_assets.py, versioned.
func crestSrcset() string {
	return assets.Srcset("/static/img/crest-320.webp 320w, /static/img/crest-640.webp 640w, /static/img/crest-1024.webp 1024w")
}

// initial is the first letter or digit of a name, upper-cased, for the
// badge of a member without an avatar.
func initial(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	if r, _ := utf8.DecodeRuneInString(name); r != utf8.RuneError {
		return string(r)
	}
	return "?"
}

// swatch is the style attribute of a colour swatch. The loader only lets
// #rrggbb values through, so the value is safe to put in CSS.
func swatch(hex string) templ.SafeCSS { return templ.SafeCSS("--swatch: " + hex + ";") }
