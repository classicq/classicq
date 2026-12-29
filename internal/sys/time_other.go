// Copyright (C) 2026 classicQ contributors
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package sys

import "time"

var startTime = time.Now()

// Seconds returns a monotonic time in seconds. Only differences mean
// anything.
func Seconds() float64 {
	return time.Since(startTime).Seconds()
}

// Micros returns the clock of Seconds in microseconds.
func Micros() uint64 {
	return uint64(time.Since(startTime).Microseconds())
}
