package wiki

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if got := r.Header.Get("User-Agent"); got != userAgent {
			t.Errorf("User-Agent = %q, want %q", got, userAgent)
		}
		q := r.URL.Query()
		if q.Get("action") != "query" || q.Get("generator") != "search" || q.Get("gsrsearch") != "Albert Einstein" || q.Get("formatversion") != "2" {
			t.Errorf("unexpected query params: %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"query": {
				"pages": [
					{
						"title": "Albert Einstein",
						"extract": "Albert Einstein was a German-born\ntheoretical physicist.",
						"fullurl": "https://en.wikipedia.org/wiki/Albert_Einstein"
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	origURL := apiURL
	apiURL = srv.URL
	defer func() { apiURL = origURL }()

	got, err := search("Albert Einstein")
	if err != nil {
		t.Fatalf("search() error = %v", err)
	}
	want := "Albert Einstein was a German-born theoretical physicist. (https://en.wikipedia.org/wiki/Albert_Einstein)"
	if got != want {
		t.Errorf("search() = %q, want %q", got, want)
	}
}

func TestSearchNoResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"batchcomplete": true}`))
	}))
	defer srv.Close()

	origURL := apiURL
	apiURL = srv.URL
	defer func() { apiURL = origURL }()

	got, err := search("nonexistentxyz")
	if err != nil {
		t.Fatalf("search() error = %v", err)
	}
	if got != "No result." {
		t.Errorf("search() = %q, want %q", got, "No result.")
	}
}

func TestSearchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	origURL := apiURL
	apiURL = srv.URL
	defer func() { apiURL = origURL }()

	_, err := search("golang")
	if err == nil {
		t.Fatal("search() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("search() error = %q, want 429", err.Error())
	}
}

func TestPageString(t *testing.T) {
	tests := []struct {
		name string
		p    page
		want string
	}{
		{
			name: "extract and url",
			p:    page{Title: "Go", Extract: "  Go  is\nfast. ", FullURL: "https://en.wikipedia.org/wiki/Go"},
			want: "Go is fast. (https://en.wikipedia.org/wiki/Go)",
		},
		{
			name: "extract only",
			p:    page{Extract: "Go is fast."},
			want: "Go is fast.",
		},
		{
			name: "empty extract falls back to title and url",
			p:    page{Title: "Go", FullURL: "https://en.wikipedia.org/wiki/Go"},
			want: "Go (https://en.wikipedia.org/wiki/Go)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.p.String(); got != tc.want {
				t.Errorf("String() = %q, want %q", got, tc.want)
			}
		})
	}

	u := "https://en.wikipedia.org/wiki/Go"
	got := (page{Extract: strings.Repeat("é", 300), FullURL: u}).String()
	if utf8.RuneCountInString(got) != maxLen || !strings.HasSuffix(got, "... ("+u+")") || !utf8.ValidString(got) {
		t.Errorf("unexpected truncation: len=%d valid=%v %q", utf8.RuneCountInString(got), utf8.ValidString(got), got)
	}
}
