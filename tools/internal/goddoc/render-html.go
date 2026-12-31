package goddoc

import (
	_ "embed"
	"html/template"
	"io"
	"strings"
	"unicode"
)

//go:embed page.html.tpl
var pageTemplate string

var page = template.Must(template.New("page").Parse(pageTemplate))

// htmlPage is what page.html.tpl renders. The template does no logic of its
// own beyond looping, so the content matches the Markdown output.
type htmlPage struct {
	Title      string
	Components []htmlComponent
	Resources  []htmlComponent
	// ResourcesNote introduces the resources.
	ResourcesNote string
}

type htmlComponent struct {
	ID, Key, GoType, Type string
	Doc                   []string
	Internal              bool
	Rows                  []fieldRow
	Features              []string
}

// paragraphs splits doc text at blank lines.
func paragraphs(text string) []string {
	var out []string
	for p := range strings.SplitSeq(text, "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// anchorID is the anchor of a component or resource: prefix and its key with
// every character but letters, digits, '-' and '_' replaced by '-'.
func anchorID(prefix string, c *component) string {
	return prefix + strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '-'
	}, c.Key)
}

// renderHTML writes doc as one self-contained HTML page.
func renderHTML(w io.Writer, doc *document) error {
	return page.Execute(w, htmlPage{
		Title:         doc.Title,
		Components:    htmlComponents("comp-", doc.Components),
		Resources:     htmlComponents("res-", doc.Resources),
		ResourcesNote: resourcesNote,
	})
}

// htmlComponents returns list as the template needs it, with anchors that
// start with prefix.
func htmlComponents(prefix string, list []*component) []htmlComponent {
	var out []htmlComponent
	for _, c := range list {
		out = append(out, htmlComponent{
			ID: anchorID(prefix, c), Key: c.Key, GoType: c.GoType, Type: c.Type, Doc: paragraphs(c.Doc),
			Internal: c.Internal, Rows: c.Rows, Features: c.Features,
		})
	}
	return out
}
