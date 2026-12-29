// Copyright (C) 2026 classicQ contributors
//
// This program is free software; you can redistribute it and/or
// modify it under the terms of the GNU General Public License
// as published by the Free Software Foundation; either version 2
// of the License, or (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
//
// See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program; if not, write to the Free Software
// Foundation, Inc., 59 Temple Place - Suite 330, Boston, MA  02111-1307, USA.

// Package sys is the layer under the engine: the clock and the sleep the
// frame limiter spins on, UDP and TCP sockets over the net package, the
// program arguments, the executable and user directories, stderr capture
// for a GUI process, fatal errors and the shutdown hook the host installs.
// It knows nothing about the game. From sys_sdl.c, sys_io_posix.c and
// sys_io_win32.c, sys_net.h with net_win32.c and net_posix.c, sleep.c and
// the address part of net.c.
package sys
