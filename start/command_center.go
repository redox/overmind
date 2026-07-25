package start

import (
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/DarthSim/overmind/v2/protocol"
	"github.com/DarthSim/overmind/v2/utils"
)

const (
	headerProcess = "PROCESS"
	headerPid     = "PID"
	headerStatus  = "STATUS"
)

type commandCenter struct {
	cmd      *command
	listener net.Listener
	stop     atomic.Bool

	SocketPath string
	Network    string
}

func newCommandCenter(cmd *command, socket, network string) *commandCenter {
	return &commandCenter{
		cmd:        cmd,
		SocketPath: socket,
		Network:    network,
	}
}

func (c *commandCenter) Start() (err error) {
	if c.listener, err = net.Listen(c.Network, c.SocketPath); err != nil {
		if c.Network == "unix" && strings.Contains(err.Error(), "address already in use") {
			err = fmt.Errorf("it looks like Overmind is already running. If it's not, remove %s and try again", c.SocketPath)
		}
		return
	}

	go func(c *commandCenter) {
		for {
			if conn, err := c.listener.Accept(); err == nil {
				go c.handleConnection(conn)
			}

			if c.stop.Load() {
				break
			}
		}
	}(c)

	return nil
}

func (c *commandCenter) Stop() {
	c.stop.Store(true)
	c.listener.Close()
}

func (c *commandCenter) handleConnection(conn net.Conn) {
	re := regexp.MustCompile(`\S+`)

	utils.ScanLines(conn, func(b []byte) bool {
		args := re.FindAllString(string(b), -1)

		if len(args) == 0 {
			return true
		}

		cmd := args[0]

		if len(args) > 1 {
			args = args[1:]
		} else {
			args = []string{}
		}

		switch cmd {
		case "restart":
			c.processRestart(args)
		case "stop":
			c.processStop(args)
		case "quit":
			c.processQuit()
		case "kill":
			c.processKill()
		case "get-connection":
			c.processGetConnection(args, conn)
		case "echo":
			c.processEcho(conn)
		case "status":
			c.processStatus(conn)
		case "watch":
			c.processWatch(args, conn)
			return false
		case "control":
			c.processControl(args, conn)
			return false
		}

		return true
	})
}

func (c *commandCenter) processRestart(args []string) {
	for _, p := range c.cmd.processes {
		if len(args) == 0 {
			p.Restart()
			continue
		}

		for _, pattern := range args {
			if utils.WildcardMatch(pattern, p.Name) {
				p.Restart()
				break
			}
		}
	}
}

func (c *commandCenter) processStop(args []string) {
	for _, p := range c.cmd.processes {
		if len(args) == 0 {
			p.Stop(true)
			continue
		}

		for _, pattern := range args {
			if utils.WildcardMatch(pattern, p.Name) {
				p.Stop(true)
				break
			}
		}
	}
}

func (c *commandCenter) processKill() {
	for _, p := range c.cmd.processes {
		p.Kill(false)
	}
}

func (c *commandCenter) processQuit() {
	c.cmd.Quit()
}

func (c *commandCenter) processGetConnection(args []string, conn net.Conn) {
	var proc *process

	if len(args) > 0 {
		name := args[0]

		for _, p := range c.cmd.processes {
			if name == p.Name {
				proc = p
				break
			}
		}
	} else {
		proc = c.cmd.processes[0]
	}

	if proc != nil {
		fmt.Fprintf(conn, "%s %s\n", proc.tmux.Socket, proc.WindowID())
	} else {
		fmt.Fprintln(conn, "")
	}
}

func (c *commandCenter) processEcho(conn net.Conn) {
	c.cmd.output.Echo(conn)
}

func (c *commandCenter) processWatch(args []string, conn net.Conn) {
	enc := json.NewEncoder(conn)

	if len(args) < 1 {
		_ = enc.Encode(protocol.WatchFrame{Type: protocol.WatchFrameError, Error: "usage: watch <version> [after_seq]"})
		return
	}

	version, err := strconv.Atoi(args[0])
	if err != nil || version != protocol.WatchVersion {
		_ = enc.Encode(protocol.WatchFrame{
			Type:  protocol.WatchFrameError,
			Error: fmt.Sprintf("unsupported watch version %q (supported: %d)", args[0], protocol.WatchVersion),
		})
		return
	}

	var afterSeq uint64
	if len(args) > 1 {
		afterSeq, err = strconv.ParseUint(args[1], 10, 64)
		if err != nil {
			_ = enc.Encode(protocol.WatchFrame{Type: protocol.WatchFrameError, Error: "invalid after_seq"})
			return
		}
	}

	ch, history, lastSeq := c.cmd.hub.Subscribe(afterSeq)
	defer c.cmd.hub.Unsubscribe(ch)

	procs := make([]protocol.ProcessSnapshot, len(c.cmd.processes))
	for i, p := range c.cmd.processes {
		procs[i] = p.Snapshot()
	}

	frame := protocol.WatchFrame{
		Type: protocol.WatchFrameSnapshot,
		Snapshot: &protocol.Snapshot{
			Version:   protocol.WatchVersion,
			Title:     c.cmd.title,
			Processes: procs,
			LastSeq:   lastSeq,
		},
		History: history,
	}
	if err := enc.Encode(frame); err != nil {
		return
	}

	for e := range ch {
		ev := e
		if err := enc.Encode(protocol.WatchFrame{Type: protocol.WatchFrameEvent, Event: &ev}); err != nil {
			return
		}
	}
}

func (c *commandCenter) processControl(args []string, conn net.Conn) {
	enc := json.NewEncoder(conn)

	write := func(res protocol.ControlResult) {
		_ = enc.Encode(res)
	}

	if len(args) < 2 {
		write(protocol.ControlResult{OK: false, Error: "usage: control <version> <action> [process]"})
		return
	}

	version, err := strconv.Atoi(args[0])
	if err != nil || version != protocol.WatchVersion {
		write(protocol.ControlResult{
			OK:    false,
			Error: fmt.Sprintf("unsupported control version %q (supported: %d)", args[0], protocol.WatchVersion),
		})
		return
	}

	action := args[1]
	switch action {
	case "quit":
		c.processQuit()
		write(protocol.ControlResult{OK: true, Action: "quit"})
	case "restart", "stop":
		if len(args) < 3 || args[2] == "" {
			write(protocol.ControlResult{OK: false, Action: action, Error: "process name required"})
			return
		}
		name := args[2]
		var proc *process
		for _, p := range c.cmd.processes {
			if p.Name == name {
				proc = p
				break
			}
		}
		if proc == nil {
			write(protocol.ControlResult{OK: false, Action: action, Process: name, Error: "unknown process"})
			return
		}
		if action == "restart" {
			proc.Restart()
		} else {
			proc.Stop(true)
		}
		write(protocol.ControlResult{OK: true, Action: action, Process: name})
	default:
		write(protocol.ControlResult{OK: false, Action: action, Error: "unknown action"})
	}
}

func (c *commandCenter) processStatus(conn net.Conn) {
	maxNameLen := 9
	for _, p := range c.cmd.processes {
		if l := len(p.Name); l > maxNameLen {
			maxNameLen = l
		}
	}

	fmt.Fprint(conn, headerProcess)
	for i := maxNameLen - len(headerProcess); i > -1; i-- {
		conn.Write([]byte{' '})
	}

	fmt.Fprint(conn, headerPid)
	fmt.Fprint(conn, "       ")
	fmt.Fprintln(conn, headerStatus)

	for _, p := range c.cmd.processes {
		utils.FprintRpad(conn, p.Name, maxNameLen+1)
		utils.FprintRpad(conn, strconv.Itoa(p.PID()), 10)

		if p.Dead() || p.KeepingAlive() {
			fmt.Fprintln(conn, "dead")
		} else {
			fmt.Fprintln(conn, "running")
		}
	}
	conn.Close()
}
