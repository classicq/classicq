// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package host owns the parts of the game and runs them. It creates the
// client, the window, the renderer, the mixer and the screens, registers
// their variables and commands in a fixed order, runs the frame and shuts
// everything down. It also writes and loads the configuration files. It
// draws nothing and parses nothing itself. From host.c, common.c and
// config_manager.c.
package host
