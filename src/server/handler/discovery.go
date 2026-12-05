package handler

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

var llmsMarkdownLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)

func safeLLMLine(value string) string {
	value = strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(value))
	return html.EscapeString(value)
}

func sanitizeLLMSMarkdown(content string) string {
	content = llmsMarkdownLink.ReplaceAllStringFunc(content, func(match string) string {
		parts := llmsMarkdownLink.FindStringSubmatch(match)
		if len(parts) != 3 || !validLLMSLink(parts[2]) {
			if len(parts) > 1 {
				return parts[1]
			}
			return ""
		}
		return match
	})
	return html.EscapeString(content)
}

func validLLMSLink(target string) bool {
	parsed, err := url.Parse(target)
	if err != nil {
		return false
	}
	if parsed.Scheme != "" {
		return parsed.Scheme == "https" && parsed.Host != ""
	}
	return parsed.Host == "" && !strings.HasPrefix(target, "//") && !strings.ContainsAny(target, "\\\r\n")
}

func publicDiscoveryRoutes(routes []string) []string {
	public := make([]string, 0, len(routes))
	for _, route := range routes {
		method, path, ok := strings.Cut(route, " ")
		if !ok || method != "GET" || path == "" || !isPublicDiscoveryPath(path) {
			continue
		}
		public = append(public, route)
	}
	return public
}

func isPublicDiscoveryPath(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		switch segment {
		case "metrics", "mcp", "preferences", "tokens", "operator", "admin":
			return false
		}
	}
	return true
}
