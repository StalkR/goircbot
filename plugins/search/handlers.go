// Package search implements a plugin to search the Web with Tavily.
package search

import (
	"fmt"
	"log"
	"strings"

	"github.com/StalkR/goircbot/bot"
	"github.com/StalkR/goircbot/lib/tavily"
)

const maxLen = 250

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-3]) + "..."
}

func format(r *tavily.Response) string {
	if answer := strings.Join(strings.Fields(r.Answer), " "); answer != "" {
		if len(r.Results) > 0 && r.Results[0].URL != "" {
			u := r.Results[0].URL
			if budget := maxLen - len([]rune(u)) - 3; budget > 20 {
				return fmt.Sprintf("%s (%s)", truncate(answer, budget), u)
			}
		}
	}
	return truncate(r.String(), maxLen)
}

func find(e *bot.Event, apiKey string) {
	term := strings.TrimSpace(e.Args)
	if len(term) == 0 {
		return
	}
	r, err := tavily.Search(apiKey, term)
	if err != nil {
		log.Println("search:", err)
		return
	}
	s := format(r)
	if s == "" {
		e.Bot.Privmsg(e.Target, "No result.")
		return
	}
	e.Bot.Privmsg(e.Target, s)
}

// Register registers the plugin with a bot.
func Register(b bot.Bot, apiKey string) {
	b.Commands().Add("search", bot.Command{
		Help:    "search the Web with Tavily",
		Handler: func(e *bot.Event) { find(e, apiKey) },
		Pub:     true,
		Priv:    true,
		Hidden:  false})
}
