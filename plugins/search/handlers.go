// Package search implements a plugin to search the Web with Tavily.
package search

import (
	"log"
	"strings"

	"github.com/StalkR/goircbot/bot"
	"github.com/StalkR/goircbot/lib/tavily"
	"github.com/StalkR/goircbot/lib/truncate"
)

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
	s := r.String()
	if s == "" {
		e.Bot.Privmsg(e.Target, "No result.")
		return
	}
	e.Bot.Privmsg(e.Target, truncate.String(s, 250))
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
