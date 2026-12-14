// Package markdown splits Markdown source into independently searchable sections.
package markdown

import (
	"regexp"
	"strings"
)

// atxHeading recognizes ATX headings outside fenced code blocks.
var atxHeading = regexp.MustCompile(`^[ ]{0,3}(#{1,6})[\t ]+(.+?)[\t ]*#*[\t ]*$`)

// Section is a non-overlapping block of source text under a Markdown heading.
type Section struct {
	// Heading is the associated heading text, when one exists.
	Heading string
	// Level is the heading depth, or zero for preamble text.
	Level int
	// Parent is the parent section index, or -1 for a root section.
	Parent int
	// Body is the source text belonging exclusively to this section.
	Body string
	// Start and End are one-based inclusive source line positions.
	Start int
	End   int
}

// Split separates Markdown at ATX headings and ignores headings in fenced code.
func Split(source string) []Section {
	lines := strings.Split(source, "\n")
	sections := make([]Section, 0)
	current := Section{Parent: -1, Start: 1}
	stack := make([]int, 7)
	for i := range stack {
		stack[i] = -1
	}
	var fence byte
	fenceLen := 0
	flush := func(end int) {
		current.End = end
		current.Body = strings.TrimSuffix(current.Body, "\n")
		if current.Body != "" || current.Heading != "" {
			sections = append(sections, current)
		}
	}
	for i, line := range lines {
		if fence != 0 {
			trimmedLeft := strings.TrimLeft(line, " ")
			if strings.HasPrefix(trimmedLeft, strings.Repeat(string(fence), fenceLen)) && strings.Trim(trimmedLeft, string(fence)) == "" {
				fence = 0
			}
			current.Body += line + "\n"
			continue
		}
		trimmedLeft := strings.TrimLeft(line, " ")
		if len(trimmedLeft) >= 3 && (trimmedLeft[0] == '`' || trimmedLeft[0] == '~') {
			n := 0
			for n < len(trimmedLeft) && trimmedLeft[n] == trimmedLeft[0] {
				n++
			}
			if n >= 3 {
				fence, fenceLen = trimmedLeft[0], n
				current.Body += line + "\n"
				continue
			}
		}
		match := atxHeading.FindStringSubmatch(line)
		if match != nil {
			flush(i)
			level := len(match[1])
			parent := -1
			for l := level - 1; l > 0; l-- {
				if stack[l] >= 0 {
					parent = stack[l]
					break
				}
			}
			current = Section{Heading: strings.TrimSpace(match[2]), Level: level, Parent: parent, Start: i + 1}
			stack[level] = len(sections)
			for l := level + 1; l < len(stack); l++ {
				stack[l] = -1
			}
			continue
		}
		current.Body += line + "\n"
	}
	flush(len(lines))
	return sections
}
