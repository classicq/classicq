// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Command cqconsole runs the client without display and sound: each line
// from stdin goes to the command buffer and one frame runs. With -dump
// <file> and +playdemo it plays the demo on a fixed clock and writes the
// state dump instead. Run it from a directory holding id1/ with
// CLASSICQ_USERDATA pointing at a scratch folder.
package main

import (
	"bufio"
	"fmt"
	"os"

	"github.com/classicq/classicq/internal/cmd"
	"github.com/classicq/classicq/internal/dump"
	"github.com/classicq/classicq/internal/host"
)

func main() {
	host.Init(append(os.Args, "-nodisplay", "-nosound"))

	if dump.Active() {
		host.RunDump()
		return
	}

	sc := bufio.NewScanner(os.Stdin)
	fmt.Print("] ")
	for sc.Scan() {
		line := sc.Text()
		if line == "quit" {
			break
		}
		cmd.AddText(line + "\n")
		host.Frame(0.016)
		fmt.Print("] ")
	}
}
