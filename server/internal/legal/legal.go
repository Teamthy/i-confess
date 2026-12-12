// Package legal holds the privacy policy and terms of service.
//
// These two Markdown files are the only copy. The API serves them at
// GET /site/legal/{kind} and the website's /privacy and /terms pages render
// that response, following the rule that the front end shows content served by
// the API rather than its own bundled text. Each file may open with an HTML
// comment holding review notes; Document strips it before serving.
package legal

import (
	"embed"
	"regexp"
	"strings"
)

//go:embed privacy.md terms.md
var files embed.FS

// Document is one policy, ready to render.
type Document struct {
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Updated  string `json:"updated"`
	Markdown string `json:"markdown"`
}

var (
	reviewNote  = regexp.MustCompile(`(?s)\A\s*<!--.*?-->\s*`)
	updatedLine = regexp.MustCompile(`(?m)^\*\*Last updated:\*\*\s*(.+)$`)
)

// Kinds lists the documents that exist, in display order.
var Kinds = []string{"privacy", "terms"}

// Get returns the named document, or false when there is no such kind.
func Get(kind string) (Document, bool) {
	known := false
	for _, k := range Kinds {
		known = known || k == kind
	}
	if !known {
		return Document{}, false
	}
	raw, err := files.ReadFile(kind + ".md")
	if err != nil {
		return Document{}, false
	}
	md := reviewNote.ReplaceAllString(string(raw), "")
	doc := Document{Kind: kind, Markdown: strings.TrimSpace(md) + "\n"}
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "# ") {
			doc.Title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
			break
		}
	}
	if m := updatedLine.FindStringSubmatch(md); m != nil {
		doc.Updated = strings.TrimSpace(m[1])
	}
	return doc, true
}
