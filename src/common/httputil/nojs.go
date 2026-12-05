package httputil

import (
	"bytes"
	"net/url"
	"strings"

	xhtml "golang.org/x/net/html"
)

// RenderNoJSHTML removes executable JavaScript from a server-rendered page.
func RenderNoJSHTML(source string) string {
	document, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return source
	}
	replaceResponsiveNavigation(document)
	removeJavaScript(document)
	var output bytes.Buffer
	if err := xhtml.Render(&output, document); err != nil {
		return source
	}
	return output.String()
}

func removeJavaScript(node *xhtml.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == xhtml.ElementNode && child.Data == "script" {
			node.RemoveChild(child)
			child = next
			continue
		}
		if child.Type == xhtml.ElementNode {
			if isResponsiveNavigationControl(child) || hasAttribute(child, "data-js-bookmark") ||
				hasAttribute(child, "data-js-copy-page") || hasAttribute(child, "data-js-copy-link") ||
				hasAttribute(child, "data-js-copy-visible") {
				node.RemoveChild(child)
				child = next
				continue
			}
			if hasAttribute(child, "data-js-copy") {
				if value, ok := attributeValue(child, "data-copy"); ok && value != "" {
					node.InsertBefore(copyValueFallback(value), child)
				}
				node.RemoveChild(child)
				child = next
				continue
			}
			if child.Data == "summary" && hasClass(child, "toc-toggle") {
				removeAttribute(child, "onclick")
			}
			if child.Data == "ol" && attributeEquals(child, "id", "tocList") {
				removeAttribute(child, "hidden")
			}
		}
		removeJavaScript(child)
		if child.Type == xhtml.ElementNode && child.Data == "html" {
			setAttribute(child, "data-render-mode", "no-js")
		}
		if child.Type == xhtml.ElementNode {
			attributes := child.Attr[:0]
			for _, attribute := range child.Attr {
				key := strings.ToLower(attribute.Key)
				if strings.HasPrefix(key, "on") || javascriptURLAttribute(key, attribute.Val) {
					continue
				}
				attributes = append(attributes, attribute)
			}
			child.Attr = attributes
		}
		child = next
	}
}

func replaceResponsiveNavigation(node *xhtml.Node) {
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if child.Type == xhtml.ElementNode && child.Data == "nav" && hasClass(child, "nav-links") {
			alternative := &xhtml.Node{Type: xhtml.ElementNode, Data: "nav"}
			alternative.Attr = []xhtml.Attribute{
				{Key: "class", Val: "nav-links"},
				{Key: "data-no-js-alternative", Val: "navigation"},
			}
			if id, ok := attributeValue(child, "id"); ok {
				alternative.Attr = append(alternative.Attr, xhtml.Attribute{Key: "id", Val: id})
			}
			if label, ok := attributeValue(child, "aria-label"); ok {
				alternative.Attr = append(alternative.Attr, xhtml.Attribute{Key: "aria-label", Val: label})
			}
			for link := child.FirstChild; link != nil; {
				linkNext := link.NextSibling
				if link.Type == xhtml.ElementNode && link.Data == "a" {
					child.RemoveChild(link)
					alternative.AppendChild(link)
				}
				link = linkNext
			}
			node.InsertBefore(alternative, child)
			node.RemoveChild(child)
			child = next
			continue
		}
		replaceResponsiveNavigation(child)
		child = next
	}
}

func isResponsiveNavigationControl(node *xhtml.Node) bool {
	if attributeEquals(node, "id", "nav-toggle") || attributeEquals(node, "id", "nav-panel") {
		return true
	}
	return hasClass(node, "nav-toggle") || hasClass(node, "nav-overlay") || hasClass(node, "nav-panel")
}

func copyValueFallback(value string) *xhtml.Node {
	fallback := &xhtml.Node{Type: xhtml.ElementNode, Data: "span"}
	fallback.Attr = []xhtml.Attribute{
		{Key: "class", Val: "no-js-copy-fallback"},
		{Key: "tabindex", Val: "0"},
	}
	fallback.AppendChild(&xhtml.Node{Type: xhtml.TextNode, Data: value})
	return fallback
}

func hasAttribute(node *xhtml.Node, key string) bool {
	_, ok := attributeValue(node, key)
	return ok
}

func attributeEquals(node *xhtml.Node, key, value string) bool {
	got, ok := attributeValue(node, key)
	return ok && got == value
}

func attributeValue(node *xhtml.Node, key string) (string, bool) {
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, key) {
			return attribute.Val, true
		}
	}
	return "", false
}

func setAttribute(node *xhtml.Node, key, value string) {
	for index := range node.Attr {
		if strings.EqualFold(node.Attr[index].Key, key) {
			node.Attr[index].Val = value
			return
		}
	}
	node.Attr = append(node.Attr, xhtml.Attribute{Key: key, Val: value})
}

func removeAttribute(node *xhtml.Node, key string) {
	attributes := node.Attr[:0]
	for _, attribute := range node.Attr {
		if !strings.EqualFold(attribute.Key, key) {
			attributes = append(attributes, attribute)
		}
	}
	node.Attr = attributes
}

func hasClass(node *xhtml.Node, class string) bool {
	value, ok := attributeValue(node, "class")
	if !ok {
		return false
	}
	for _, candidate := range strings.Fields(value) {
		if candidate == class {
			return true
		}
	}
	return false
}

func javascriptURLAttribute(key, value string) bool {
	switch key {
	case "href", "src", "action", "formaction", "xlink:href":
	default:
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && strings.EqualFold(parsed.Scheme, "javascript")
}
