package manpage

import (
	"html"
	"strings"
)

// ParseRenderedText converts the repository's pre-rendered catalog source into
// a page without claiming that the rendered text is original roff or mdoc.
func ParseRenderedText(content, name, section string) *Page {
	text := normalizeRenderedText(content)
	lines := strings.Split(text, "\n")
	title := name + "(" + section + ")"
	if len(lines) > 0 && strings.TrimSpace(lines[0]) != "" {
		title = strings.TrimSpace(lines[0])
	}
	body := strings.TrimSpace(strings.TrimPrefix(text, lines[0]))
	description := body
	if paragraphs := strings.SplitN(body, "\n\n", 2); len(paragraphs) > 0 {
		description = strings.TrimSpace(paragraphs[0])
	}
	if len([]rune(description)) > 1000 {
		description = string([]rune(description)[:1000])
	}
	return &Page{
		Name:            name,
		Section:         section,
		Title:           title,
		Description:     description,
		SourceFormat:    "text",
		SourceRaw:       content,
		ContentHTML:     "<pre>" + html.EscapeString(text) + "</pre>",
		ContentText:     text,
		ContentMarkdown: text,
		SearchText:      text,
	}
}

func normalizeRenderedText(content string) string {
	input := []rune(strings.ReplaceAll(content, "\r\n", "\n"))
	output := make([]rune, 0, len(input))
	for index := 0; index < len(input); index++ {
		current := input[index]
		if current != '\b' {
			output = append(output, current)
			continue
		}
		if index+1 >= len(input) {
			continue
		}
		next := input[index+1]
		index++
		if len(output) == 0 {
			output = append(output, next)
			continue
		}
		previous := output[len(output)-1]
		switch {
		case previous == next, next == '_':
		case previous == '_':
			output[len(output)-1] = next
		default:
			output[len(output)-1] = next
		}
	}
	return strings.TrimSpace(string(output))
}
