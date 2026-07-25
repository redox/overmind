package start

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"time"

	"github.com/DarthSim/overmind/v2/tui"
)

const (
	flagUI             = "--ui"
	flagUIShort        = "-u"
	flagDaemonize      = "--daemonize"
	flagDaemonizeShort = "-D"
)

// LaunchWithUI starts Overmind as a background master, then attaches the TUI.
func LaunchWithUI(socketPath, network string, args []string) error {
	if err := tui.ValidateTTY(); err != nil {
		return err
	}

	masterArgs, err := RewriteStartArgsForMaster(args)
	if err != nil {
		return err
	}

	cmd := exec.Command(masterArgs[0], masterArgs[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = nil
	cmd.Env = os.Environ()

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to start Overmind master: %w", err)
	}

	if err := WaitForSocket(network, socketPath, 10*time.Second); err != nil {
		return err
	}

	return tui.Run(network, socketPath)
}

// RewriteStartArgsForMaster strips --ui/-u and ensures --daemonize so the
// master runs in the background.
func RewriteStartArgsForMaster(args []string) ([]string, error) {
	if len(args) < 2 {
		return nil, fmt.Errorf("invalid args for start --ui")
	}

	out := make([]string, 0, len(args)+1)
	out = append(out, args[0])

	hasDaemonize := false
	startIdx := -1

	for i := 1; i < len(args); i++ {
		a := args[i]
		switch a {
		case flagUI, flagUIShort:
			continue
		case flagDaemonize, flagDaemonizeShort:
			hasDaemonize = true
		}
		if a == "start" || a == "s" {
			startIdx = len(out)
		}
		out = append(out, a)
	}

	if startIdx < 0 {
		return nil, fmt.Errorf("start command not found in args")
	}

	if !hasDaemonize {
		// Insert after the start token.
		insertAt := startIdx + 1
		out = append(out[:insertAt], append([]string{flagDaemonize}, out[insertAt:]...)...)
	}

	return out, nil
}

// WaitForSocket polls until the command socket accepts connections.
func WaitForSocket(network, path string, timeout time.Duration) error {
	if network == "" {
		network = "unix"
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout(network, path, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		lastErr = err
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for Overmind socket %s (%v)", path, lastErr)
}
