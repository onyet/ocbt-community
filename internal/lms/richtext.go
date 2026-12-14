package lms

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

// maxBodyBytes bounds a materi/tugas body after sanitization.
const maxBodyBytes = 60_000

var bodyPolicy = newBodyPolicy()

func newBodyPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "strong", "b", "em", "i", "u", "s", "h2", "h3", "h4",
		"blockquote", "ul", "ol", "li", "hr", "code", "pre")
	p.AllowStandardURLs()
	p.AllowAttrs("href").OnElements("a")
	p.RequireNoFollowOnLinks(true)
	p.AddTargetBlankToFullyQualifiedLinks(true)
	return p
}

var htmlTag = regexp.MustCompile(`<[a-zA-Z/!]`)

// RenderBody turns a stored or submitted body into safe HTML. Text that holds
// no markup (all content created before the rich text editor) is escaped and
// wrapped so its line breaks survive; anything else goes through a strict
// allow-list that has no images, scripts, styles or event handlers.
func RenderBody(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !htmlTag.MatchString(raw) {
		escaped := html.EscapeString(strings.ReplaceAll(raw, "\r\n", "\n"))
		return "<p>" + strings.ReplaceAll(escaped, "\n", "<br>") + "</p>"
	}
	return strings.TrimSpace(bodyPolicy.Sanitize(raw))
}

func prepareBody(raw string) (string, error) {
	out := RenderBody(raw)
	if len(out) > maxBodyBytes {
		return "", fmt.Errorf("isi terlalu panjang")
	}
	return out, nil
}
