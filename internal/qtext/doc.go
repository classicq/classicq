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

// Package qtext handles text the way Quake does: C string semantics where
// they change results (NUL-terminated buffers, truncation to buffer sizes,
// atoi and atof of the C library and the Quake parsers next to them), the
// token parser of config files and entity lumps, the command line
// tokenizer that every command handler reads its arguments from, colour
// codes, the readable-character table, file name rules. It prints nothing
// and reads no files. From common.c, cmd.c, utils.c, tokenize_string.c and
// the string helpers of the port.
package qtext
