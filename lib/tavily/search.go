// Package tavily implements web search using the Tavily API.
package tavily

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

var apiURL = "https://api.tavily.com/search"

// Response is from the Tavily Search API JSON response.
type Response struct {
	Query   string   `json:"query"`
	Answer  string   `json:"answer"`
	Results []Result `json:"results"`
}

// Result is a single search result from the Tavily Search API.
type Result struct {
	Title   string  `json:"title"`
	URL     string  `json:"url"`
	Content string  `json:"content"`
	Score   float64 `json:"score"`
}

func compactSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// String formats a search result on one line.
func (r *Result) String() string {
	if content := compactSpaces(r.Content); content != "" {
		return fmt.Sprintf("%s - %s", r.URL, content)
	}
	if title := compactSpaces(r.Title); title != "" {
		return fmt.Sprintf("%s - %s", r.URL, title)
	}
	return r.URL
}

// String formats a search response on one line.
// It prefers the generated answer (with the top result URL when available)
// and falls back to the first result.
func (r *Response) String() string {
	if answer := compactSpaces(r.Answer); answer != "" {
		if len(r.Results) > 0 && r.Results[0].URL != "" {
			return fmt.Sprintf("%s - %s", r.Results[0].URL, answer)
		}
		return answer
	}
	if len(r.Results) > 0 {
		return r.Results[0].String()
	}
	return ""
}

type searchRequest struct {
	Query         string `json:"query"`
	SearchDepth   string `json:"search_depth"`
	IncludeAnswer string `json:"include_answer"`
}

type errorResponse struct {
	Detail struct {
		Error string `json:"error"`
	} `json:"detail"`
}

// Search searches a query using the Tavily Search API and returns a Response.
func Search(apiKey, query string) (*Response, error) {
	body, err := json.Marshal(searchRequest{
		Query:         query,
		SearchDepth:   "basic",
		IncludeAnswer: "basic",
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, apiURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var er errorResponse
		if err := json.NewDecoder(resp.Body).Decode(&er); err == nil && er.Detail.Error != "" {
			return nil, fmt.Errorf("tavily: %s: %s", resp.Status, er.Detail.Error)
		}
		return nil, fmt.Errorf("tavily: %s", resp.Status)
	}

	var r Response
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}
