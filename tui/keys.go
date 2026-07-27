package tui

import "charm.land/bubbles/v2/key"

const (
	keyTab           = "tab"
	keyShiftTab      = "shift+tab"
	keyUp            = "up"
	keyDown          = "down"
	keyLeft          = "left"
	keyRight         = "right"
	keyPgUp          = "pgup"
	keyPgDown        = "pgdown"
	keyHome          = "home"
	keyEnd           = "end"
	keyEnter         = "enter"
	keyEsc           = "esc"
	keyQuestion      = "?"
	keySearch        = "/"
	keyFilter        = "%"
	keyNext          = "n"
	keyPrevious      = "N"
	keyCtrlP         = "ctrl+p"
	keyFollow        = "f"
	keyRestart       = "r"
	keyStop          = "s"
	keyKill          = "x"
	keyDetach        = "d"
	keyQuit          = "q"
	keyProcesses     = "p"
	keyCtrlC         = "ctrl+c"
	keyJ             = "j"
	keyK             = "k"
	keyH             = "h"
	keyL             = "l"
	keyAttach        = "a"
	keyWrap          = "w"
	keyVisual        = "v"
	keyVisualLine    = "V"
	keyVisualLineAlt = "shift+v"
	keyYank          = "y"
	keyCopySuper     = "super+c"
)

type globalKeyMap struct {
	NextStream      key.Binding
	PreviousStream  key.Binding
	ProcessSwitcher key.Binding
	Search          key.Binding
	Filter          key.Binding
	CommandPalette  key.Binding
	Help            key.Binding
	Detach          key.Binding
	Quit            key.Binding
}

type workspaceKeyMap struct {
	Up         key.Binding
	Down       key.Binding
	Left       key.Binding
	Right      key.Binding
	PageUp     key.Binding
	PageDown   key.Binding
	Home       key.Binding
	End        key.Binding
	Follow     key.Binding
	FocusLogs  key.Binding
	BlurLogs   key.Binding
	Wrap       key.Binding
	Attach     key.Binding
	Restart    key.Binding
	Stop       key.Binding
	Kill       key.Binding
	Next       key.Binding
	Previous   key.Binding
	Visual     key.Binding
	VisualLine key.Binding
	Yank       key.Binding
	Copy       key.Binding
}

var globalKeys = globalKeyMap{
	NextStream:      key.NewBinding(key.WithKeys(keyTab)),
	PreviousStream:  key.NewBinding(key.WithKeys(keyShiftTab)),
	ProcessSwitcher: key.NewBinding(key.WithKeys(keyProcesses)),
	Search:          key.NewBinding(key.WithKeys(keySearch)),
	Filter:          key.NewBinding(key.WithKeys(keyFilter)),
	CommandPalette:  key.NewBinding(key.WithKeys(keyCtrlP)),
	Help:            key.NewBinding(key.WithKeys(keyQuestion)),
	Detach:          key.NewBinding(key.WithKeys(keyDetach)),
	Quit:            key.NewBinding(key.WithKeys(keyQuit, keyCtrlC)),
}

var workspaceKeys = workspaceKeyMap{
	Up:         key.NewBinding(key.WithKeys(keyUp, keyK)),
	Down:       key.NewBinding(key.WithKeys(keyDown, keyJ)),
	Left:       key.NewBinding(key.WithKeys(keyLeft, keyH)),
	Right:      key.NewBinding(key.WithKeys(keyRight, keyL)),
	PageUp:     key.NewBinding(key.WithKeys(keyPgUp)),
	PageDown:   key.NewBinding(key.WithKeys(keyPgDown)),
	Home:       key.NewBinding(key.WithKeys(keyHome)),
	End:        key.NewBinding(key.WithKeys(keyEnd)),
	Follow:     key.NewBinding(key.WithKeys(keyFollow)),
	FocusLogs:  key.NewBinding(key.WithKeys(keyEnter)),
	BlurLogs:   key.NewBinding(key.WithKeys(keyEsc)),
	Wrap:       key.NewBinding(key.WithKeys(keyWrap)),
	Attach:     key.NewBinding(key.WithKeys(keyAttach)),
	Restart:    key.NewBinding(key.WithKeys(keyRestart)),
	Stop:       key.NewBinding(key.WithKeys(keyStop)),
	Kill:       key.NewBinding(key.WithKeys(keyKill)),
	Next:       key.NewBinding(key.WithKeys(keyNext)),
	Previous:   key.NewBinding(key.WithKeys(keyPrevious)),
	Visual:     key.NewBinding(key.WithKeys(keyVisual)),
	VisualLine: key.NewBinding(key.WithKeys(keyVisualLine, keyVisualLineAlt)),
	Yank:       key.NewBinding(key.WithKeys(keyYank)),
	Copy:       key.NewBinding(key.WithKeys(keyCopySuper)),
}

const (
	minWidth  = 40
	minHeight = 12
	maxRecent = 6
)
