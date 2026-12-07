package api

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var manyNewlines = regexp.MustCompile(`\n{3,}`)

// Text is the HTML of a status as text: paragraphs separated by an empty
// line, links as Mastodon shows them (without the parts it hides).
func Text(content string) string {
	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return content
	}
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		if n.Type == html.ElementNode {
			class := " " + attr(n, "class") + " "
			switch {
			case n.Data == "br":
				b.WriteString("\n")
				return
			case n.Data == "span" && strings.Contains(class, " invisible "):
				return
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			switch {
			case n.Data == "span" && strings.Contains(class, " ellipsis "):
				b.WriteString("…")
			case n.Data == "p", n.Data == "blockquote", n.Data == "pre",
				n.Data == "ul", n.Data == "ol":
				b.WriteString("\n\n")
			case n.Data == "li":
				b.WriteString("\n")
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.TrimSpace(manyNewlines.ReplaceAllString(b.String(), "\n\n"))
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// Links are the URLs that the HTML of a status links to, in full (Text
// shows them shortened), but not its mentions and hashtags.
func Links(content string) []string {
	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return nil
	}
	var links []string
	seen := map[string]bool{}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			class := " " + attr(n, "class") + " "
			href := attr(n, "href")
			if (strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://")) &&
				!strings.Contains(class, " mention ") && !strings.Contains(class, " hashtag ") && !seen[href] {
				seen[href] = true
				links = append(links, href)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return links
}
