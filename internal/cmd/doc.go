// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package cmd runs console commands: the command buffers (the main one,
// the one the server stuffs, the safe one for message triggers and the
// teamplay one), the command registry, aliases, legacy names, macros and
// the expansion of $cvar and $macro in a command line. The client hooks in
// the frame time, the server command filter and the forwarding of unknown
// commands. From cmd.c.
package cmd
