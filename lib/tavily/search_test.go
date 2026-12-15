package tavily

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer test-key")
		}
		var req searchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Query != "golang" || req.SearchDepth != "basic" || req.IncludeAnswer != "basic" {
			t.Errorf("request = %+v, want query=golang depth=basic answer=basic", req)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"query": "golang",
			"answer": "Go is an open source\nprogramming language.",
			"results": [
				{
					"title": "The Go Programming Language",
					"url": "https://go.dev/",
					"content": "Build simple,   secure,\nscalable systems with Go.",
					"score": 0.99
				}
			]
		}`))
	}))
	defer srv.Close()

	origURL := apiURL
	apiURL = srv.URL
	defer func() { apiURL = origURL }()

	got, err := Search("test-key", "golang")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	want := "Go is an open source programming language. (https://go.dev/)"
	if got.String() != want {
		t.Errorf("Response.String() = %q, want %q", got.String(), want)
	}
	wantResult := "https://go.dev/ - Build simple, secure, scalable systems with Go."
	if got.Results[0].String() != wantResult {
		t.Errorf("Result.String() = %q, want %q", got.Results[0].String(), wantResult)
	}
}

func TestSearchError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":{"error":"Unauthorized: missing or invalid API key."}}`))
	}))
	defer srv.Close()

	origURL := apiURL
	apiURL = srv.URL
	defer func() { apiURL = origURL }()

	_, err := Search("bad-key", "golang")
	if err == nil {
		t.Fatal("Search() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid API key") {
		t.Errorf("Search() error = %q, want 401 and invalid API key", err.Error())
	}
}

func TestResponseString(t *testing.T) {
	tests := []struct {
		name string
		resp Response
		want string
	}{
		{
			name: "answer with url",
			resp: Response{
				Answer:  "  Short\n answer.  ",
				Results: []Result{{URL: "https://example.com", Content: "snippet"}},
			},
			want: "Short answer. (https://example.com)",
		},
		{
			name: "answer without results",
			resp: Response{Answer: "Just an answer."},
			want: "Just an answer.",
		},
		{
			name: "fallback to first result",
			resp: Response{
				Results: []Result{{URL: "https://example.com", Content: "first   snippet"}},
			},
			want: "https://example.com - first snippet",
		},
		{
			name: "result without content falls back to title",
			resp: Response{
				Results: []Result{{URL: "https://example.com", Title: "Example Title"}},
			},
			want: "https://example.com - Example Title",
		},
		{
			name: "empty",
			resp: Response{},
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.resp.String(); got != tc.want {
				t.Errorf("String() = %q, want %q", got, tc.want)
			}
		})
	}
}
