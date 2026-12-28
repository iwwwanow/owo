package renderer

import (
	"strings"
	"testing"
)

func TestMarkdownToHTML(t *testing.T) {
	out := string(MarkdownToHTML([]byte("# Title\n\n[site](https://example.com)\n\n**bold**\n")))
	for _, want := range []string{
		`<h1 id="title">Title</h1>`,
		`<a href="https://example.com" target="_blank">site</a>`,
		`<strong>bold</strong>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("MarkdownToHTML missing %q\ngot: %s", want, out)
		}
	}
	if got := string(MarkdownToHTML(nil)); got != "" {
		t.Errorf("MarkdownToHTML(nil) = %q, want empty", got)
	}
}
