package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/DarthSim/overmind/v2/protocol"
)

const (
	controlActionQuit    = "quit"
	controlActionRestart = "restart"
	controlActionStop    = "stop"
)

// Client talks to an Overmind master over the command socket.
type Client struct {
	Network    string
	SocketPath string
}

// ConnectionInfo is the tmux attach target for a process.
type ConnectionInfo struct {
	Socket   string
	WindowID string
}

// Backend is the transport used by the TUI model.
type Backend interface {
	Watch(context.Context, uint64) (<-chan protocol.WatchFrame, error)
	Control(context.Context, string, string) (protocol.ControlResult, error)
	GetConnection(context.Context, string) (ConnectionInfo, error)
}

var _ Backend = (*Client)(nil)

func (c *Client) dial() (net.Conn, error) {
	network := c.Network
	if network == "" {
		network = "unix"
	}
	path := c.SocketPath
	if path == "" {
		path = "./.overmind.sock"
	}
	return net.Dial(network, path)
}

// Watch connects and streams snapshot/history then live events.
// Events with Seq <= lastSeq are omitted from history (server-side).
// The returned channel is closed when the watch ends or ctx is cancelled.
func (c *Client) Watch(ctx context.Context, lastSeq uint64) (<-chan protocol.WatchFrame, error) {
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}

	cmd := fmt.Sprintf("watch %d", protocol.WatchVersion)
	if lastSeq > 0 {
		cmd = fmt.Sprintf("watch %d %d", protocol.WatchVersion, lastSeq)
	}
	if _, err := fmt.Fprintln(conn, cmd); err != nil {
		conn.Close()
		return nil, err
	}

	out := make(chan protocol.WatchFrame, 64)
	go func() {
		defer close(out)
		defer conn.Close()

		dec := json.NewDecoder(conn)
		for {
			var frame protocol.WatchFrame
			if err := dec.Decode(&frame); err != nil {
				if err != io.EOF && ctx.Err() == nil {
					select {
					case out <- protocol.WatchFrame{Type: protocol.WatchFrameError, Error: err.Error()}:
					case <-ctx.Done():
					}
				}
				return
			}

			select {
			case out <- frame:
			case <-ctx.Done():
				return
			}

			if frame.Type == protocol.WatchFrameError {
				return
			}
		}
	}()

	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	return out, nil
}

// Control sends a versioned control command and returns the result.
func (c *Client) Control(ctx context.Context, action, process string) (protocol.ControlResult, error) {
	conn, err := c.dial()
	if err != nil {
		return protocol.ControlResult{}, err
	}
	defer conn.Close()

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	var cmd string
	switch action {
	case controlActionQuit:
		cmd = fmt.Sprintf("control %d quit", protocol.WatchVersion)
	case controlActionRestart, controlActionStop:
		if process == "" {
			return protocol.ControlResult{OK: false, Action: action, Error: "process name required"}, nil
		}
		cmd = fmt.Sprintf("control %d %s %s", protocol.WatchVersion, action, process)
	default:
		return protocol.ControlResult{OK: false, Action: action, Error: "unknown action"}, nil
	}

	if _, err := fmt.Fprintln(conn, cmd); err != nil {
		return protocol.ControlResult{}, err
	}

	var res protocol.ControlResult
	if err := json.NewDecoder(conn).Decode(&res); err != nil {
		return protocol.ControlResult{}, err
	}
	return res, nil
}

// GetConnection resolves the tmux socket/window for a process.
func (c *Client) GetConnection(ctx context.Context, process string) (ConnectionInfo, error) {
	conn, err := c.dial()
	if err != nil {
		return ConnectionInfo{}, err
	}
	defer conn.Close()

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	if _, writeErr := fmt.Fprintf(conn, "get-connection %s\n", process); writeErr != nil {
		return ConnectionInfo{}, writeErr
	}

	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return ConnectionInfo{}, err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return ConnectionInfo{}, fmt.Errorf("unknown process %q", process)
	}
	parts := strings.SplitN(line, " ", 2)
	if len(parts) < 2 {
		return ConnectionInfo{}, fmt.Errorf("invalid get-connection response")
	}
	return ConnectionInfo{Socket: parts[0], WindowID: parts[1]}, nil
}
