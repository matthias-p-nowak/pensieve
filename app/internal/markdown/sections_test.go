package markdown

import "testing"

// TestSplitKeepsFencedHeadingsInBody checks section hierarchy and code fences.
func TestSplitKeepsFencedHeadingsInBody(t *testing.T) {
	source := "preamble\n# Root\nroot text\n## Child\n```md\n# Not a heading\n```\nchild text\n# Next\nnext text"
	sections := Split(source)
	if len(sections) != 4 {
		t.Fatalf("got %d sections, want 4", len(sections))
	}
	if sections[0].Body != "preamble" || sections[0].Parent != -1 {
		t.Fatalf("unexpected preamble: %#v", sections[0])
	}
	if sections[1].Heading != "Root" || sections[1].Parent != -1 {
		t.Fatalf("unexpected root section: %#v", sections[1])
	}
	if sections[2].Heading != "Child" || sections[2].Parent != 1 {
		t.Fatalf("unexpected child section: %#v", sections[2])
	}
	if sections[3].Heading != "Next" || sections[3].Parent != -1 {
		t.Fatalf("unexpected next section: %#v", sections[3])
	}
	if got := sections[2].Body; got != "```md\n# Not a heading\n```\nchild text" {
		t.Fatalf("child body = %q", got)
	}
}
