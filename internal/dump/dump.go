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

// Writer is the open dump, nil while the dump is off. Packages with their
// own records write to it directly.
var Writer *bufio.Writer
var osFile *os.File

// FPS is the fixed frame rate of a dump run.
var FPS = 77

// Seed seeds the random generator of a dump run.
var Seed = 1

// Open opens the dump file, or leaves the dump off when file is "". The
// host sets FPS and Seed from the command line before.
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

// Active reports whether a dump is open.
func Active() bool {
	return Writer != nil
}

// FrameTime returns the length of one frame on the fixed clock.
func FrameTime() float64 {
	return 1.0 / float64(FPS)
}

// Close flushes and closes the dump.
func Close() {
	if Writer == nil {
		return
	}
	Writer.Flush()
	osFile.Close()
	Writer = nil
	osFile = nil
}

// Float32Hex formats f as the hex of its bits.
func Float32Hex(f float32) string { return fmt.Sprintf("%08x", math.Float32bits(f)) }

// Float64Hex formats d as the hex of its bits.
func Float64Hex(d float64) string { return fmt.Sprintf("%016x", math.Float64bits(d)) }

// Header writes the first record: the demo and the run settings.
func Header(demo string) {
	if Writer == nil {
		return
	}
	fmt.Fprintf(Writer, "H %s fps=%d seed=%d\n", demo, FPS, Seed)
}

// Message records the start of a server message: its sequence and size.
func Message(sequence, size int) {
	if Writer == nil {
		return
	}
	fmt.Fprintf(Writer, "M %d %d\n", sequence, size)
}

// Svc records one server command read from the message.
func Svc(cmd int) {
	if Writer == nil {
		return
	}
	fmt.Fprintf(Writer, "m %d\n", cmd)
}
