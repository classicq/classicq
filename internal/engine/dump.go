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

package engine

import (
	"bufio"
	"fmt"
	"math"
	"os"
)

// State dump: with -dump <file> the client runs a demo on a fixed clock and
// writes its state as text, one record per line, floats as the hex of their
// IEEE bits. Two dumps of the same demo diff directly.

var Dump_file *bufio.Writer
var dump_osfile *os.File
var Dump_fps = 77
var Dump_seed = 1

// Dump_Init opens the dump file; "" leaves the dump off. The host sets
// dump_fps and dump_seed from the command line before.
func Dump_Init(file string) error {
	if file == "" {
		return nil
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	dump_osfile = f
	Dump_file = bufio.NewWriterSize(f, 1<<20)
	return nil
}

func Dump_Active() bool {
	return Dump_file != nil
}

func Dump_FrameTime() float64 {
	return 1.0 / float64(Dump_fps)
}

func Dump_End() {
	if Dump_file == nil {
		return
	}
	Dump_file.Flush()
	dump_osfile.Close()
	Dump_file = nil
	dump_osfile = nil
}

func Hf(f float32) string { return fmt.Sprintf("%08x", math.Float32bits(f)) }
func Hd(d float64) string { return fmt.Sprintf("%016x", math.Float64bits(d)) }
