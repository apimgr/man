package httputil

import (
	"fmt"
	"html"
	"strings"
	"unicode"

	xhtml "golang.org/x/net/html"
)

// HTML2TextConverter renders server-side HTML as readable terminal text.
func HTML2TextConverter(source string, width int) string {
	if width < 40 {
		width = 80
	}
	if width > 160 {
		width = 160
	}
	document, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return ensureTextNewline(stripHTMLTags(source))
	}
	var output strings.Builder
	for node := document.FirstChild; node != nil; node = node.NextSibling {
		renderHTMLNode(&output, node, width)
	}
	return ensureTextNewline(cleanTextBlocks(output.String()))
}

func renderHTMLNode(output *strings.Builder, node *xhtml.Node, width int) {
	if node.Type == xhtml.TextNode {
		text := strings.Join(strings.Fields(html.UnescapeString(node.Data)), " ")
		if text != "" {
			if output.Len() > 0 {
				last := output.String()[output.Len()-1]
				if !unicode.IsSpace(rune(last)) && !strings.ContainsRune("([{`", rune(last)) {
					output.WriteByte(' ')
				}
			}
			output.WriteString(text)
		}
		return
	}
	if node.Type != xhtml.ElementNode {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			renderHTMLNode(output, child, width)
		}
		return
	}
	switch strings.ToLower(node.Data) {
	case "script", "style", "form", "input", "button", "select", "textarea", "svg", "noscript", "head", "title", "meta", "link":
		return
	case "h1":
		text := strings.ToUpper(inlineMarkup(node))
		writeTextBlock(output, strings.Repeat("═", width)+"\n"+centerTerminalText(text, width)+"\n"+strings.Repeat("═", width), width)
		return
	case "h2":
		writeTextBlock(output, "─── "+inlineMarkup(node)+" ───", width)
		return
	case "h3":
		writeTextBlock(output, "► "+inlineMarkup(node), width)
		return
	case "p":
		writeTextBlock(output, wrapTerminalText(inlineMarkup(node), width), width)
		return
	case "ul", "ol":
		renderHTMLList(output, node, width, node.Data == "ol")
		return
	case "a":
		output.WriteString(inlineMarkup(node))
		return
	case "strong", "b":
		output.WriteString("*" + inlineMarkup(node) + "*")
		return
	case "em", "i":
		output.WriteString("_" + inlineMarkup(node) + "_")
		return
	case "code":
		output.WriteString("`" + inlineMarkup(node) + "`")
		return
	case "pre":
		lines := strings.Split(strings.TrimRight(rawText(node), "\n"), "\n")
		for index, line := range lines {
			if index > 0 {
				output.WriteByte('\n')
			}
			output.WriteString("    " + line)
		}
		writeBlankLine(output)
		return
	case "table":
		renderHTMLTable(output, node, width)
		return
	case "hr":
		writeTextBlock(output, strings.Repeat("─", width), width)
		return
	case "blockquote":
		lines := strings.Split(wrapTerminalText(inlineMarkup(node), width-2), "\n")
		for _, line := range lines {
			output.WriteString("│ " + line + "\n")
		}
		writeBlankLine(output)
		return
	case "br":
		output.WriteByte('\n')
		return
	case "li":
		return
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		renderHTMLNode(output, child, width)
	}
}

func renderHTMLList(output *strings.Builder, list *xhtml.Node, width int, ordered bool) {
	writeBlankLine(output)
	index := 0
	for item := list.FirstChild; item != nil; item = item.NextSibling {
		if item.Type != xhtml.ElementNode || item.Data != "li" {
			continue
		}
		index++
		prefix := "  • "
		if ordered {
			prefix = fmt.Sprintf("  %d. ", index)
		}
		wrapped := strings.Split(wrapTerminalText(inlineText(item), width-len(prefix)), "\n")
		output.WriteString(prefix + wrapped[0] + "\n")
		for _, line := range wrapped[1:] {
			output.WriteString(strings.Repeat(" ", len(prefix)) + line + "\n")
		}
	}
	writeBlankLine(output)
}

func renderHTMLTable(output *strings.Builder, table *xhtml.Node, width int) {
	rows := tableRows(table)
	if len(rows) == 0 {
		return
	}
	columns := 0
	for _, row := range rows {
		if len(row) > columns {
			columns = len(row)
		}
	}
	if columns == 0 {
		return
	}
	widths := make([]int, columns)
	for _, row := range rows {
		for column, cell := range row {
			length := terminalLength(cell)
			if length > widths[column] {
				widths[column] = length
			}
		}
	}
	for column := range widths {
		if widths[column] < 3 {
			widths[column] = 3
		}
	}
	for totalWidth(widths) > width {
		largest := 0
		for column := range widths {
			if widths[column] > widths[largest] {
				largest = column
			}
		}
		if widths[largest] <= 3 {
			break
		}
		widths[largest]--
	}
	writeBlankLine(output)
	writeTableBorder(output, widths)
	for rowIndex, row := range rows {
		cells := make([][]string, columns)
		lineCount := 1
		for column := 0; column < columns; column++ {
			value := ""
			if column < len(row) {
				value = row[column]
			}
			cells[column] = wrapTableCell(value, widths[column])
			if len(cells[column]) > lineCount {
				lineCount = len(cells[column])
			}
		}
		for line := 0; line < lineCount; line++ {
			output.WriteString("│")
			for column := range widths {
				value := ""
				if line < len(cells[column]) {
					value = cells[column][line]
				}
				padding := widths[column] - terminalLength(value) + 1
				if padding < 1 {
					padding = 1
				}
				output.WriteString(" " + value + strings.Repeat(" ", padding) + "│")
			}
			output.WriteByte('\n')
		}
		if rowIndex == 0 {
			writeTableBorder(output, widths)
		}
	}
	writeTableBorder(output, widths)
	writeBlankLine(output)
}

func tableRows(node *xhtml.Node) [][]string {
	var rows [][]string
	if node.Type == xhtml.ElementNode && node.Data == "tr" {
		var row []string
		for cell := node.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type == xhtml.ElementNode && (cell.Data == "th" || cell.Data == "td") {
				row = append(row, inlineText(cell))
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
		return rows
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		rows = append(rows, tableRows(child)...)
	}
	return rows
}

func writeTableBorder(output *strings.Builder, widths []int) {
	output.WriteRune('├')
	for column, width := range widths {
		output.WriteString(strings.Repeat("─", width+2))
		if column == len(widths)-1 {
			output.WriteString("┤\n")
		} else {
			output.WriteRune('┼')
		}
	}
}

func totalWidth(widths []int) int {
	total := len(widths) + 1
	for _, width := range widths {
		total += width + 2
	}
	return total
}

func wrapTableCell(value string, width int) []string {
	lines := strings.Split(wrapTerminalText(value, width), "\n")
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func inlineText(node *xhtml.Node) string {
	var output strings.Builder
	var visit func(*xhtml.Node)
	visit = func(current *xhtml.Node) {
		if current.Type == xhtml.TextNode {
			text := strings.Join(strings.Fields(html.UnescapeString(current.Data)), " ")
			if text != "" {
				if output.Len() > 0 {
					output.WriteByte(' ')
				}
				output.WriteString(text)
			}
			return
		}
		if current.Type == xhtml.ElementNode && (current.Data == "script" || current.Data == "style" || current.Data == "form") {
			return
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(node)
	return strings.Join(strings.Fields(output.String()), " ")
}

func inlineMarkup(node *xhtml.Node) string {
	var render func(*xhtml.Node) string
	render = func(current *xhtml.Node) string {
		if current.Type == xhtml.TextNode {
			return html.UnescapeString(current.Data)
		}
		if current.Type != xhtml.ElementNode {
			var value strings.Builder
			for child := current.FirstChild; child != nil; child = child.NextSibling {
				value.WriteString(render(child))
			}
			return value.String()
		}
		var value strings.Builder
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			value.WriteString(render(child))
		}
		text := value.String()
		switch current.Data {
		case "script", "style", "form", "input", "button", "select", "textarea", "svg", "noscript":
			return ""
		case "strong", "b":
			return "*" + text + "*"
		case "em", "i":
			return "_" + text + "_"
		case "code":
			return "`" + text + "`"
		case "a":
			href := html.UnescapeString(attribute(current, "href"))
			if href != "" && strings.TrimSpace(text) != "" && href != strings.TrimSpace(text) {
				return text + " [" + href + "]"
			}
		}
		return text
	}
	return strings.Join(strings.Fields(render(node)), " ")
}

func rawText(node *xhtml.Node) string {
	var output strings.Builder
	var visit func(*xhtml.Node)
	visit = func(current *xhtml.Node) {
		if current.Type == xhtml.TextNode {
			output.WriteString(html.UnescapeString(current.Data))
			return
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(node)
	return strings.TrimRight(output.String(), "\n")
}

func attribute(node *xhtml.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func centerTerminalText(value string, width int) string {
	padding := width - terminalLength(value)
	if padding <= 0 {
		return value
	}
	left := padding / 2
	return strings.Repeat(" ", left) + value
}

func terminalLength(value string) int {
	return len([]rune(value))
}

func wrapTerminalText(value string, width int) string {
	if width < 1 {
		width = 1
	}
	words := strings.Fields(value)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	line := ""
	for _, word := range words {
		if terminalLength(word) > width {
			if line != "" {
				lines = append(lines, line)
			}
			remaining := []rune(word)
			for len(remaining) > width {
				lines = append(lines, string(remaining[:width]))
				remaining = remaining[width:]
			}
			line = string(remaining)
			continue
		}
		if line == "" {
			line = word
		} else if terminalLength(line)+1+terminalLength(word) > width {
			lines = append(lines, line)
			line = word
		} else {
			line += " " + word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func writeTextBlock(output *strings.Builder, value string, _ int) {
	writeBlankLine(output)
	output.WriteString(strings.TrimSpace(value) + "\n")
	writeBlankLine(output)
}

func writeBlankLine(output *strings.Builder) {
	if output.Len() == 0 {
		return
	}
	value := output.String()
	trailing := len(value) - len(strings.TrimRight(value, "\n"))
	switch trailing {
	case 0, 1:
		output.WriteByte('\n')
	}
}

func cleanTextBlocks(value string) string {
	lines := strings.Split(value, "\n")
	cleaned := make([]string, 0, len(lines))
	empty := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			empty++
			if empty > 2 {
				continue
			}
		} else {
			empty = 0
		}
		cleaned = append(cleaned, line)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

func ensureTextNewline(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return value + "\n"
}

func stripHTMLTags(value string) string {
	var output strings.Builder
	insideTag := false
	for _, character := range value {
		if character == '<' {
			insideTag = true
			continue
		}
		if character == '>' {
			insideTag = false
			output.WriteByte(' ')
			continue
		}
		if !insideTag {
			output.WriteRune(character)
		}
	}
	return strings.Join(strings.Fields(output.String()), " ")
}
