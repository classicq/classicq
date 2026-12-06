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

package dump

import (
	"bufio"
	"fmt"
	"math"
	"os"
)

// State dump: with -dump <file> the client runs a demo on a fixed clock and
// writes its state as text, one record per line, floats as the hex of their
// IEEE bits. Two dumps of the same demo diff directly.

var Writer *bufio.Writer
var osFile *os.File
var FPS = 77
var Seed = 1

// Open opens the dump file; "" leaves the dump off. The host sets
// dump_fps and dump_seed from the command line before.
func Open(file string) error {
	if file == "" {
		return nil
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	osFile = f
	Writer = bufio.NewWriterSize(f, 1<<20)
	return nil
}

func Active() bool {
	return Writer != nil
}

func FrameTime() float64 {
	return 1.0 / float64(FPS)
}

func Close() {
	if Writer == nil {
		return
	}
	Writer.Flush()
	osFile.Close()
	Writer = nil
	osFile = nil
}

func Float32Hex(f float32) string { return fmt.Sprintf("%08x", math.Float32bits(f)) }
func Float64Hex(d float64) string { return fmt.Sprintf("%016x", math.Float64bits(d)) }

func Header(demo string) {
	if Writer == nil {
		return
	}
	fmt.Fprintf(Writer, "H %s fps=%d seed=%d\n", demo, FPS, Seed)
}

// start of CL_ParseServerMessage: the netchan sequence and the message size
func Message(sequence, size int) {
	if Writer == nil {
		return
	}
	fmt.Fprintf(Writer, "M %d %d\n", sequence, size)
}

// every svc_* taken out of the message
func Svc(cmd int) {
	if Writer == nil {
		return
	}
	fmt.Fprintf(Writer, "m %d\n", cmd)
}
