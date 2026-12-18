package tmdb

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"status_code":7,"status_message":"Invalid API key.","success":false}`))
			return
		}
		switch r.URL.Path {
		case "/search/multi":
			switch r.URL.Query().Get("query") {
			case "matrix":
				w.Write([]byte(`{"results":[
					{"id":1,"media_type":"person"},
					{"id":603,"media_type":"movie"}
				]}`))
			case "breaking bad":
				w.Write([]byte(`{"results":[{"id":1396,"media_type":"tv"}]}`))
			case "person only":
				w.Write([]byte(`{"results":[{"id":6384,"media_type":"person"}]}`))
			default:
				w.Write([]byte(`{"results":[]}`))
			}
		case "/movie/603":
			if r.URL.Query().Get("append_to_response") != "credits" {
				t.Errorf("unexpected append_to_response: %q", r.URL.Query().Get("append_to_response"))
			}
			w.Write([]byte(`{
				"id":603,
				"title":"The Matrix",
				"release_date":"1999-03-31",
				"runtime":136,
				"genres":[{"name":"Action"},{"name":"Science Fiction"},{"name":"Thriller"},{"name":"Adventure"}],
				"vote_average":8.267,
				"vote_count":29538,
				"credits":{
					"cast":[{"name":"Keanu Reeves"},{"name":"Laurence Fishburne"},{"name":"Carrie-Anne Moss"},{"name":"Hugo Weaving"}],
					"crew":[{"job":"Producer","name":"Joel Silver"},{"job":"Director","name":"Lana Wachowski"},{"job":"Director","name":"Lilly Wachowski"},{"job":"Director","name":"Extra Director"}]
				}
			}`))
		case "/tv/1396":
			w.Write([]byte(`{
				"id":1396,
				"name":"Breaking Bad",
				"first_air_date":"2008-01-20",
				"number_of_seasons":5,
				"genres":[{"name":"Drama"},{"name":"Crime"}],
				"vote_average":9.0,
				"vote_count":19342,
				"created_by":[{"name":"Vince Gilligan"}],
				"credits":{
					"cast":[{"name":"Bryan Cranston"},{"name":"Aaron Paul"},{"name":"Anna Gunn"}]
				}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	origURL := apiURL
	apiURL = srv.URL
	defer func() { apiURL = origURL }()

	for _, tt := range []struct {
		query string
		want  string
	}{
		{
			query: "matrix",
			want:  "The Matrix (1999) - Action, Science Fiction, Thriller - Lana Wachowski, Lilly Wachowski - Keanu Reeves, Laurence Fishburne, Carrie-Anne Moss - 2h16m - 8.3 - https://www.themoviedb.org/movie/603",
		},
		{
			query: "breaking bad",
			want:  "Breaking Bad (2008) - Drama, Crime - Vince Gilligan - Bryan Cranston, Aaron Paul, Anna Gunn - 5 seasons - 9.0 - https://www.themoviedb.org/tv/1396",
		},
	} {
		got, err := search("test-key", tt.query)
		if err != nil {
			t.Errorf("search(%q): unexpected error: %v", tt.query, err)
			continue
		}
		if got.String() != tt.want {
			t.Errorf("search(%q):\n got: %s\nwant: %s", tt.query, got.String(), tt.want)
		}
	}

	for _, q := range []string{"nonexistent", "person only"} {
		if _, err := search("test-key", q); !errors.Is(err, errNotFound) {
			t.Errorf("search(%q): got err %v; want %v", q, err, errNotFound)
		}
	}

	if _, err := search("bad-key", "matrix"); err == nil || !strings.Contains(err.Error(), "Invalid API key.") {
		t.Errorf("search with bad key: got err %v; want Invalid API key.", err)
	}
}

func TestTitleString(t *testing.T) {
	for _, tt := range []struct {
		name  string
		title title
		want  string
	}{
		{
			name: "movie exact hours and year-only date",
			title: title{
				mediaType:   "movie",
				ID:          1,
				Title:       "Two Hours",
				ReleaseDate: "2020",
				Runtime:     120,
			},
			want: "Two Hours (2020) - 2h - https://www.themoviedb.org/movie/1",
		},
		{
			name: "short film under one hour",
			title: title{
				mediaType: "movie",
				ID:        2,
				Title:     "Short",
				Runtime:   5,
			},
			want: "Short - 5m - https://www.themoviedb.org/movie/2",
		},
		{
			name: "single season tv",
			title: title{
				mediaType:       "tv",
				ID:              87108,
				Name:            "Chernobyl",
				FirstAirDate:    "2019-05-06",
				NumberOfSeasons: 1,
				VoteAverage:     8.735,
				VoteCount:       8676,
			},
			want: "Chernobyl (2019) - 1 season - 8.7 - https://www.themoviedb.org/tv/87108",
		},
		{
			name: "unrated minimal",
			title: title{
				mediaType:   "movie",
				ID:          3,
				Title:       "Upcoming",
				VoteAverage: 8.0,
				VoteCount:   0,
			},
			want: "Upcoming - https://www.themoviedb.org/movie/3",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.title.String(); got != tt.want {
				t.Errorf("got %q; want %q", got, tt.want)
			}
		})
	}
}
