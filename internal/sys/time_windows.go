// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

package sys

import (
	"syscall"
	"unsafe"
)

// The performance counter is read directly. The Go monotonic clock on
// Windows steps with the system timer, too coarse for the connection thread
// and the sleep granularity measurement.

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	qpcAddr  = kernel32.NewProc("QueryPerformanceCounter").Addr()
	qpcFreq  = func() uint64 {
		var freq int64
		kernel32.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&freq)))
		return uint64(freq)
	}()
)

// syscall.SyscallN keeps the pointer on the stack. (*LazyProc).Call would
// move it to the heap on every call, and the frame limiter spins on this.
func performanceCounter() uint64 {
	var now int64
	syscall.SyscallN(qpcAddr, uintptr(unsafe.Pointer(&now)))
	return uint64(now)
}

// Seconds returns a monotonic time in seconds. Only differences mean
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
