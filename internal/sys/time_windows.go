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

package sys

import (
	"syscall"
	"unsafe"
)

// The Go monotonic clock on Windows steps with the system timer, too coarse
// for the connection thread and the sleep granularity measurement, so the
// performance counter is read directly.

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	qpcAddr  = kernel32.NewProc("QueryPerformanceCounter").Addr()
	qpcFreq  = func() uint64 {
		var freq int64
		kernel32.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq)))
		return uint64(freq)
	}()
)

// syscall.SyscallN keeps the pointer on the stack; (*LazyProc).Call would
// move it to the heap on every call, and the frame limiter spins on this.
func performanceCounter() uint64 {
	var now int64
	syscall.SyscallN(qpcAddr, uintptr(unsafe.Pointer(&now)))
	return uint64(now)
}

// Seconds returns a monotonic time in seconds; only differences mean
// anything.
func Seconds() float64 {
	return float64(performanceCounter()) / float64(qpcFreq)
}

// Micros returns the clock of Seconds in microseconds.
func Micros() uint64 {
	// now * 1000000 / freq, split so it cannot overflow
	now := performanceCounter()
	return now/qpcFreq*1000000 + now%qpcFreq*1000000/qpcFreq
}
