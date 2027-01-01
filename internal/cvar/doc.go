// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package cvar is the registry of console variables. A Var is declared
// with its name and default, registered once at startup in the order the
// host fixes, and read through String, Float, Int and Bool. Set runs the
// callbacks, the ruleset check and the userinfo update. The set, toggle,
// inc and cvarlist commands are here as handlers, and the command registry
// registers them. From cvar.c and cvar_groups.h.
package cvar
