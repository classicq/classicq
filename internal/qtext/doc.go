// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

// Package qtext handles text the way Quake does: C string semantics where
// they change results (NUL-terminated buffers, truncation to buffer sizes,
// atoi and atof of the C library and the Quake parsers next to them), the
// token parser of config files and entity lumps, the command line
// tokenizer that every command handler reads its arguments from, color
// codes, the readable-character table, file name rules. It prints nothing
// and reads no files. From common.c, cmd.c, utils.c, tokenize_string.c,
// qstring.c and readablechars.c.
package qtext
