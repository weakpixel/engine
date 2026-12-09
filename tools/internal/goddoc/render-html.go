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

// componentID is the anchor of a component: its key with every character
// but letters, digits, '-' and '_' replaced by '-'.
func componentID(c *component) string {
	return "comp-" + strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '-'
	}, c.Key)
}

// renderHTML writes doc as one self-contained HTML page.
func renderHTML(w io.Writer, doc *document) error {
	data := htmlPage{Title: doc.Title}
	for _, c := range doc.Components {
		data.Components = append(data.Components, htmlComponent{
			ID: componentID(c), Key: c.Key, GoType: c.GoType, Type: c.Type, Doc: paragraphs(c.Doc),
			Internal: c.Internal, Rows: c.Rows, Features: c.Features,
		})
	}
	return page.Execute(w, data)
}
