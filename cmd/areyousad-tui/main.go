package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Masrkai/areyousad/internal/storage"
	"github.com/Masrkai/areyousad/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	dbPath := flag.String("db", "monitor.db", "Path to SQLite database file")
	flag.Parse()

	store, err := storage.NewSQLiteStore(*dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing storage: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = store.Close()
		_ = ctx
	}()

	model := tui.NewModel(store)
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}
