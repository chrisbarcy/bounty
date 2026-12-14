package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/chris/bounty-board/internal/store"
	"github.com/chris/bounty-board/internal/tui"
)

func main() {
	dbPath := flag.String("db", "", "path to SQLite database file (defaults to XDG data dir)")
	printPath := flag.Bool("db-path", false, "print the resolved database path and exit")
	flag.Parse()

	if *printPath {
		p := *dbPath
		if p == "" {
			var err error
			p, err = store.DefaultDBPath()
			if err != nil {
				fmt.Fprintf(os.Stderr, "error resolving db path: %v\n", err)
				os.Exit(1)
			}
		}
		fmt.Println(p)
		return
	}

	s, err := store.Open(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening bounty database: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		_ = s.Close()
	}()

	m, err := tui.NewModel(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error initializing bounty board: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error running bounty board: %v\n", err)
		os.Exit(1)
	}
}
