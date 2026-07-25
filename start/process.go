package start

import (
	"fmt"
	"io"
	"sync"
	"syscall"
	"time"

	"github.com/DarthSim/overmind/v2/protocol"
	"github.com/DarthSim/overmind/v2/utils"
)

const runningCheckInterval = 100 * time.Millisecond

const SIGINFO syscall.Signal = 29

type process struct {
	mu sync.Mutex

	output *multiOutput
	hub    *eventHub

	pid    int
	paneID string
	state  protocol.ProcessState

	stopSignal   syscall.Signal
	canDie       bool
	canDieNow    bool
	autoRestart  bool
	keepingAlive bool
	dead         bool
	interrupted  bool
	restart      bool
	exitCode     *int

	tmux *tmuxClient

	in  io.Writer
	out io.ReadCloser

	Name    string
	Color   int
	Command string
}

func newProcess(tmux *tmuxClient, name string, color int, command string, output *multiOutput, hub *eventHub, canDie bool, autoRestart bool, stopSignal syscall.Signal) *process {
	out, in := io.Pipe()

	proc := &process{
		output: output,
		hub:    hub,
		tmux:   tmux,

		stopSignal:  stopSignal,
		canDie:      canDie,
		canDieNow:   canDie,
		autoRestart: autoRestart,
		state:       protocol.ProcessStateStarting,

		in:  in,
		out: out,

		Name:    name,
		Color:   color,
		Command: command,
	}

	tmux.AddProcess(proc)
	proc.publishStateLocked()

	return proc
}

func (p *process) WindowID() string {
	return fmt.Sprintf("%s:%s", p.tmux.Session, p.Name)
}

func (p *process) Bind(paneID string, pid int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.paneID = paneID
	p.pid = pid
	p.exitCode = nil
	if p.state == protocol.ProcessStateStarting || p.state == protocol.ProcessStateRestarting || p.state == protocol.ProcessStateRunning {
		p.state = protocol.ProcessStateRunning
		p.publishStateLocked()
	}
}

func (p *process) Snapshot() protocol.ProcessSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	return protocol.ProcessSnapshot{
		Name:        p.Name,
		PID:         p.pid,
		State:       p.state,
		Color:       p.Color,
		ExitCode:    p.exitCode,
		CanDie:      p.canDie,
		AutoRestart: p.autoRestart,
	}
}

func (p *process) PID() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pid
}

func (p *process) PaneID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paneID
}

func (p *process) Dead() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.dead
}

func (p *process) KeepingAlive() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.keepingAlive
}

func (p *process) StartObserving() {
	if !p.Running() {
		p.waitPid()

		p.mu.Lock()
		pid := p.pid
		p.mu.Unlock()

		p.output.WriteBoldLinef(p, "Started with pid %v...", pid)

		go p.scanOuput(p.out)
		go p.observe()
	}

	p.Wait()
}

func (p *process) Wait() {
	ticker := time.NewTicker(runningCheckInterval)
	defer ticker.Stop()

	for range ticker.C {
		if p.Dead() {
			return
		}
	}
}

func (p *process) Running() bool {
	pid := p.PID()
	if pid > 0 {
		err := syscall.Kill(pid, syscall.Signal(0))
		return err == nil || err == syscall.EPERM
	}

	return false
}

func (p *process) Stop(keepAlive bool) {
	p.mu.Lock()
	p.canDieNow = keepAlive
	alreadyInterrupted := p.interrupted
	p.mu.Unlock()

	if alreadyInterrupted {
		// Ok, we have tried once, time to go brutal
		p.Kill(keepAlive)
		return
	}

	p.markStopping(keepAlive)

	if p.Running() {
		p.output.WriteBoldLine(p, []byte("Interrupting..."))
		if err := p.groupSignal(p.stopSignal); err != nil {
			p.output.WriteErr(p, fmt.Errorf("Can't stop: %s", err))
		}
	}

	p.mu.Lock()
	p.interrupted = true
	p.mu.Unlock()
}

func (p *process) Kill(keepAlive bool) {
	p.mu.Lock()
	p.canDieNow = keepAlive
	p.mu.Unlock()

	if p.Running() {
		p.markStopping(keepAlive)
		p.output.WriteBoldLine(p, []byte("Killing..."))
		if err := p.groupSignal(syscall.SIGKILL); err != nil {
			p.output.WriteErr(p, fmt.Errorf("Can't kill: %s", err))
		}
	}
}

func (p *process) Info() {
	p.groupSignal(SIGINFO)
}

func (p *process) Restart() {
	p.mu.Lock()
	p.restart = true
	p.mu.Unlock()
	p.Stop(false)
}

func (p *process) waitPid() {
	ticker := time.NewTicker(runningCheckInterval)
	defer ticker.Stop()

	for range ticker.C {
		if p.PID() > 0 {
			break
		}
	}
}

func (p *process) groupSignal(s syscall.Signal) error {
	if pid := p.PID(); pid > 0 {
		return syscall.Kill(-pid, s)
	}

	return nil
}

func (p *process) scanOuput(out io.ReadCloser) {
	err := utils.ScanLines(out, func(b []byte) bool {
		p.output.WriteLine(p, b)
		return true
	})
	if err != nil {
		p.output.WriteErr(p, fmt.Errorf("Output error: %v", err))
	}
}

func (p *process) observe() {
	ticker := time.NewTicker(runningCheckInterval)
	defer ticker.Stop()

	for range ticker.C {
		if !p.Running() {
			p.mu.Lock()
			keepingAlive := p.keepingAlive
			canDieNow := p.canDieNow
			shouldRestart := p.restart || (!p.interrupted && p.autoRestart)
			paneID := p.paneID
			p.mu.Unlock()

			if !keepingAlive {
				p.out.Close()
				code := p.tmux.PaneExitCode(paneID)
				p.output.WriteBoldLinef(p, "Exited with code %d", code)

				p.mu.Lock()
				p.keepingAlive = true
				exitCode := code
				p.exitCode = &exitCode
				if canDieNow {
					p.state = protocol.ProcessStateStopped
					p.publishStateLocked()
				} else if !shouldRestart {
					p.state = protocol.ProcessStateExited
					p.publishStateLocked()
				}
				p.mu.Unlock()
			}

			p.mu.Lock()
			canDieNow = p.canDieNow
			shouldRestart = p.restart || (!p.interrupted && p.autoRestart)
			p.mu.Unlock()

			if !canDieNow {
				p.mu.Lock()
				p.keepingAlive = false
				p.pid = 0
				p.mu.Unlock()

				if shouldRestart {
					p.respawn()
				} else {
					p.mu.Lock()
					p.dead = true
					if p.state != protocol.ProcessStateExited {
						p.state = protocol.ProcessStateExited
						p.publishStateLocked()
					}
					p.mu.Unlock()
					break
				}
			}
		}
	}
}

func (p *process) respawn() {
	p.markRestarting()
	p.output.WriteBoldLine(p, []byte("Restarting..."))

	p.mu.Lock()
	p.restart = false
	p.canDieNow = p.canDie
	p.interrupted = false
	p.exitCode = nil
	p.mu.Unlock()

	p.out, p.in = io.Pipe()
	go p.scanOuput(p.out)

	p.tmux.RespawnProcess(p)

	p.waitPid()

	p.mu.Lock()
	pid := p.pid
	p.mu.Unlock()
	p.output.WriteBoldLinef(p, "Restarted with pid %v...", pid)
}

func (p *process) markStopping(keepAlive bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.canDieNow = keepAlive
	if p.state != protocol.ProcessStateStopping {
		p.state = protocol.ProcessStateStopping
		p.publishStateLocked()
	}
}

func (p *process) markStopped() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.state = protocol.ProcessStateStopped
	p.publishStateLocked()
}

func (p *process) markExited(code int) {
	p.mu.Lock()
	defer p.mu.Unlock()

	exitCode := code
	p.exitCode = &exitCode
	p.state = protocol.ProcessStateExited
	p.dead = true
	p.publishStateLocked()
}

func (p *process) markRestarting() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.state = protocol.ProcessStateRestarting
	p.publishStateLocked()
}

func (p *process) publishStateLocked() {
	if p.hub == nil {
		return
	}
	p.hub.PublishState(p.Name, p.state, p.pid, p.exitCode)
}
