// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package sys is the layer under the engine: the clock and the sleep the
// frame limiter spins on, UDP and TCP sockets over the net package, the
// program arguments, the executable and user directories, stderr capture
// for a GUI process, fatal errors and the shutdown hook the host installs.
// It knows nothing about the game. From sys_sdl.c, sys_io_posix.c and
// sys_io_win32.c, sys_net.h with net_win32.c and net_posix.c, sleep.c and
// the address part of net.c.
package sys
