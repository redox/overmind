package main

import (
	"github.com/DarthSim/overmind/v2/tui"
	"github.com/DarthSim/overmind/v2/utils"

	"github.com/urfave/cli"
)

type cmdUIHandler struct{ dialer }

func (h *cmdUIHandler) Run(c *cli.Context) error {
	utils.FatalOnErr(tui.Run(h.Network, h.SocketPath))
	return nil
}
