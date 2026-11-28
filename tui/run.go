package tui

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

// ValidateTTY ensures the UI can run in this terminal.
func ValidateTTY() error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return fmt.Errorf("overmind ui requires a TTY")
	}
	if term := os.Getenv("TERM"); term == "" || term == "dumb" {
		return fmt.Errorf("overmind ui requires a capable TERM (got %q)", term)
	}
	return nil
}

// Run starts the interactive TUI against an Overmind master.
func Run(network, socketPath string) error {
	if err := ValidateTTY(); err != nil {
		return err
	}

	remoteTCP := network == "tcp" || network == "tcp4" || network == "tcp6"
	client := &Client{Network: network, SocketPath: socketPath}
	m := NewModel(client, remoteTCP)

	// Bubble Tea v2 enables mouse reporting through View.MouseMode. Model.View
	// requests cell-motion mode so clicks and wheel events arrive in Update.
	p := tea.NewProgram(m, tea.WithFPS(30))
	final, err := p.Run()
	if err != nil {
		return err
	}

	if fm, ok := final.(Model); ok {
		if fm.detached {
			fmt.Fprintln(os.Stderr, "Detached. Reattach with `overmind ui` or quit with `overmind quit`.")
			return nil
		}
		if fm.quitting {
			return nil
		}
		if !fm.connected {
			fmt.Fprintln(os.Stderr, "Lost connection to Overmind. If the stack is still running, try `overmind ui`.")
		}
	}
	return nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}
