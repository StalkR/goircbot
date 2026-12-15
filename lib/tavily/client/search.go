// Binary client searches the Web using the Tavily API.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/StalkR/goircbot/lib/tavily"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Printf("Usage: %v <api key> <query>\n", os.Args[0])
		os.Exit(1)
	}
	r, err := tavily.Search(os.Args[1], strings.Join(os.Args[2:], " "))
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	if r.Answer != "" {
		fmt.Println("Answer:", r.Answer)
	}
	for i, item := range r.Results {
		fmt.Printf("%2d. %s\n", i+1, item.String())
	}
}
