package web

import (
	"context"
	"io"
	"net/url"

	"github.com/a-h/templ"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// notesMarkdown keeps single line breaks, since notes come from a textarea.
// Goldmark omits raw HTML by default.
var notesMarkdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(webLinksOnly{}, 1000))),
	goldmark.WithRendererOptions(html.WithHardWraps()),
)

// markdown renders source as HTML.
func markdown(source string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		return notesMarkdown.Convert([]byte(source), w)
	})
}

// webLinksOnly replaces links and images that aren't http, https, or
// relative with their text.
type webLinksOnly struct{}

func (webLinksOnly) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	var rejected []ast.Node
	// The walker never returns an error.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		// Escape destinations as the renderer does, which decodes entities
		// that could hide a scheme.
		var dest []byte
		switch n := n.(type) {
		case *ast.Link:
			dest = util.URLEscape(n.Destination, true)
		case *ast.Image:
			dest = util.URLEscape(n.Destination, true)
		case *ast.AutoLink:
			// An email's URL has no mailto scheme; the renderer adds it.
			if n.AutoLinkType == ast.AutoLinkEmail {
				rejected = append(rejected, n)
				return ast.WalkContinue, nil
			}
			dest = util.URLEscape(n.URL(source), false)
		default:
			return ast.WalkContinue, nil
		}
		if !isWebURL(string(dest)) {
			rejected = append(rejected, n)
		}
		return ast.WalkContinue, nil
	})

	for _, n := range rejected {
		parent := n.Parent()
		if link, ok := n.(*ast.AutoLink); ok {
			label := ast.NewString(link.Label(source))
			label.SetRaw(true)
			parent.ReplaceChild(parent, n, label)
			continue
		}
		for child := n.FirstChild(); child != nil; child = n.FirstChild() {
			parent.InsertBefore(parent, n, child)
		}
		parent.RemoveChild(parent, n)
	}
}

// isWebURL reports whether dest is http, https, or relative to this site.
func isWebURL(dest string) bool {
	u, err := url.Parse(dest)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https" || u.Scheme == ""
}
