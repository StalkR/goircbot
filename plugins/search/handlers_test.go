package search

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/StalkR/goircbot/lib/tavily"
)

func TestFormat(t *testing.T) {
	long := strings.Repeat("a", 300)
	u := "https://example.com/page"

	got := format(&tavily.Response{
		Answer:  long,
		Results: []tavily.Result{{URL: u}},
	})
	if utf8.RuneCountInString(got) != maxLen {
		t.Errorf("len = %d, want %d: %q", utf8.RuneCountInString(got), maxLen, got)
	}
	if !strings.HasSuffix(got, "... ("+u+")") {
		t.Errorf("got %q, want suffix %q", got, "... ("+u+")")
	}

	// Short response stays untouched.
	short := format(&tavily.Response{
		Answer:  "Short answer.",
		Results: []tavily.Result{{URL: u}},
	})
	if want := "Short answer. (" + u + ")"; short != want {
		t.Errorf("got %q, want %q", short, want)
	}

	// Fallback snippet without answer is truncated to maxLen.
	snippet := format(&tavily.Response{
		Results: []tavily.Result{{URL: u, Content: strings.Repeat("é", 300)}},
	})
	if utf8.RuneCountInString(snippet) != maxLen || !strings.HasSuffix(snippet, "...") || !utf8.ValidString(snippet) {
		t.Errorf("unexpected snippet truncation: len=%d valid=%v %q", utf8.RuneCountInString(snippet), utf8.ValidString(snippet), snippet)
	}

	// Empty response returns empty string.
	if got := format(&tavily.Response{}); got != "" {
		t.Errorf("empty format = %q, want empty", got)
	}
}
