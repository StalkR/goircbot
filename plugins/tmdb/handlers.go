// Package tmdb implements a plugin to search TMDB titles.
package tmdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/StalkR/goircbot/bot"
)

var (
	apiURL      = "https://api.themoviedb.org/3"
	errNotFound = errors.New("no results found")
)

type searchResponse struct {
	Results []struct {
		ID        int    `json:"id"`
		MediaType string `json:"media_type"`
	} `json:"results"`
}

type named struct {
	Name string `json:"name"`
}

type title struct {
	mediaType       string
	ID              int     `json:"id"`
	Title           string  `json:"title"`
	Name            string  `json:"name"`
	ReleaseDate     string  `json:"release_date"`
	FirstAirDate    string  `json:"first_air_date"`
	Genres          []named `json:"genres"`
	Runtime         int     `json:"runtime"`
	NumberOfSeasons int     `json:"number_of_seasons"`
	VoteAverage     float64 `json:"vote_average"`
	VoteCount       int     `json:"vote_count"`
	CreatedBy       []named `json:"created_by"`
	Credits         struct {
		Cast []named `json:"cast"`
		Crew []struct {
			Job  string `json:"job"`
			Name string `json:"name"`
		} `json:"crew"`
	} `json:"credits"`
}

func (t *title) String() string {
	name := t.Title
	date := t.ReleaseDate
	if t.mediaType == "tv" {
		name = t.Name
		date = t.FirstAirDate
	}
	if len(date) >= 4 {
		name = fmt.Sprintf("%s (%s)", name, date[:4])
	}
	infos := []string{name}

	if genres := names(t.Genres, 3); len(genres) > 0 {
		infos = append(infos, strings.Join(genres, ", "))
	}

	var directors []string
	if t.mediaType == "tv" {
		directors = names(t.CreatedBy, 2)
	} else {
		for _, c := range t.Credits.Crew {
			if c.Job == "Director" && c.Name != "" {
				directors = append(directors, c.Name)
				if len(directors) == 2 {
					break
				}
			}
		}
	}
	if len(directors) > 0 {
		infos = append(infos, strings.Join(directors, ", "))
	}

	if actors := names(t.Credits.Cast, 3); len(actors) > 0 {
		infos = append(infos, strings.Join(actors, ", "))
	}

	if t.mediaType == "tv" {
		if t.NumberOfSeasons > 0 {
			s := ""
			if t.NumberOfSeasons > 1 {
				s = "s"
			}
			infos = append(infos, fmt.Sprintf("%d season%s", t.NumberOfSeasons, s))
		}
	} else if t.Runtime > 0 {
		infos = append(infos, formatRuntime(t.Runtime))
	}

	if t.VoteCount > 0 && t.VoteAverage > 0 {
		infos = append(infos, fmt.Sprintf("%.1f", t.VoteAverage))
	}

	infos = append(infos, fmt.Sprintf("https://www.themoviedb.org/%s/%d", t.mediaType, t.ID))
	return strings.Join(infos, " - ")
}

func names(items []named, limit int) []string {
	var out []string
	for _, item := range items {
		if item.Name == "" {
			continue
		}
		out = append(out, item.Name)
		if len(out) == limit {
			break
		}
	}
	return out
}

func formatRuntime(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh%dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

type apiError struct {
	StatusMessage string `json:"status_message"`
}

func get(apiKey, path string, params url.Values, dst any) error {
	u := fmt.Sprintf("%s%s?%s", apiURL, path, params.Encode())
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e apiError
		if json.NewDecoder(resp.Body).Decode(&e) == nil && e.StatusMessage != "" {
			return fmt.Errorf("%s: %s", resp.Status, e.StatusMessage)
		}
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

func search(apiKey, query string) (*title, error) {
	params := url.Values{}
	params.Set("query", query)
	params.Set("language", "en-US")
	var sr searchResponse
	if err := get(apiKey, "/search/multi", params, &sr); err != nil {
		return nil, err
	}
	var id int
	var mediaType string
	for _, r := range sr.Results {
		if r.MediaType == "movie" || r.MediaType == "tv" {
			id = r.ID
			mediaType = r.MediaType
			break
		}
	}
	if mediaType == "" {
		return nil, errNotFound
	}
	detailsParams := url.Values{}
	detailsParams.Set("append_to_response", "credits")
	detailsParams.Set("language", "en-US")
	t := &title{mediaType: mediaType}
	if err := get(apiKey, fmt.Sprintf("/%s/%d", mediaType, id), detailsParams, t); err != nil {
		return nil, err
	}
	return t, nil
}

func handleTMDB(e *bot.Event, apiKey string) {
	q := strings.TrimSpace(e.Args)
	if len(q) == 0 {
		return
	}
	t, err := search(apiKey, q)
	if errors.Is(err, errNotFound) {
		e.Bot.Privmsg(e.Target, "No results found.")
		return
	}
	if err != nil {
		e.Bot.Privmsg(e.Target, fmt.Sprintf("error: %s", err))
		return
	}
	e.Bot.Privmsg(e.Target, t.String())
}

// Register registers the plugin with a bot.
func Register(b bot.Bot, apiKey string) {
	b.Commands().Add("tmdb", bot.Command{
		Help:    "tmdb <title> - search a title on TMDB",
		Handler: func(e *bot.Event) { handleTMDB(e, apiKey) },
		Pub:     true,
		Priv:    true,
		Hidden:  false})
}
