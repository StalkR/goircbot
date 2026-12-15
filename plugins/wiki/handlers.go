// Package wiki implements a plugin to search Wikipedia.
package wiki

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/StalkR/goircbot/bot"
)

var apiURL = "https://en.wikipedia.org/w/api.php"

const (
	userAgent = "goircbot (https://github.com/StalkR/goircbot)"
	maxLen    = 250
)

type apiResponse struct {
	Query struct {
		Pages []page `json:"pages"`
	} `json:"query"`
}

type page struct {
	Title   string `json:"title"`
	Extract string `json:"extract"`
	FullURL string `json:"fullurl"`
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-3]) + "..."
}

func (p page) String() string {
	if extract := strings.Join(strings.Fields(p.Extract), " "); extract != "" {
		if p.FullURL != "" {
			if budget := maxLen - len([]rune(p.FullURL)) - 3; budget > 20 {
				return fmt.Sprintf("%s (%s)", truncate(extract, budget), p.FullURL)
			}
			return truncate(fmt.Sprintf("%s (%s)", extract, p.FullURL), maxLen)
		}
		return truncate(extract, maxLen)
	}
	if p.Title != "" && p.FullURL != "" {
		return truncate(fmt.Sprintf("%s (%s)", p.Title, p.FullURL), maxLen)
	}
	return truncate(p.FullURL, maxLen)
}

func search(term string) (string, error) {
	params := url.Values{}
	params.Set("action", "query")
	params.Set("format", "json")
	params.Set("formatversion", "2")
	params.Set("generator", "search")
	params.Set("gsrsearch", term)
	params.Set("gsrlimit", "1")
	params.Set("prop", "extracts|info")
	params.Set("exintro", "1")
	params.Set("explaintext", "1")
	params.Set("exsentences", "2")
	params.Set("inprop", "url")
	params.Set("redirects", "1")

	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s?%s", apiURL, params.Encode()), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("wikipedia: %s", resp.Status)
	}

	var r apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", err
	}
	if len(r.Query.Pages) == 0 {
		return "No result.", nil
	}
	return r.Query.Pages[0].String(), nil
}

func wiki(e *bot.Event) {
	term := strings.TrimSpace(e.Args)
	if len(term) == 0 {
		return
	}
	s, err := search(term)
	if err != nil {
		e.Bot.Privmsg(e.Target, fmt.Sprintf("error: %v", err))
		return
	}
	e.Bot.Privmsg(e.Target, s)
}

// Register registers the plugin with a bot.
func Register(b bot.Bot) {
	b.Commands().Add("wiki", bot.Command{
		Help:    "search Wikipedia",
		Handler: wiki,
		Pub:     true,
		Priv:    true,
		Hidden:  false})
}
