// Copyright (C) 2007 Mark Olsen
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
	"math"
	"runtime"
	"time"

	"github.com/classicq/classicq/internal/dump"
)

// Frame limiter sleep that measures how coarse the system sleep is.
// and spins for the remainder

var sleepGranularity uint

const numSamples = 50

// sleepDist returns the distance between t and avg. The unsigned difference
// is cut to 32 bits before the absolute value is taken.
func sleepDist(t uint64, avg uint) uint {
	d := int32(uint32(t - uint64(avg)))
	if d < 0 {
		d = -d
	}
	return uint(d)
}

func measureSleepGranularity() int {
	var sleepTime [numSamples]uint64

	samples := uint(numSamples)

	for i := range numSamples {
		Sleep(time.Microsecond)
		baseTime := Micros()
		Sleep(time.Microsecond)
		sleepTime[i] = Micros() - baseTime
	}

	var avg uint
	for {
		var accum uint64
		for i := uint(0); i < samples; i++ {
			accum += sleepTime[i]
		}

		avg = uint(accum / uint64(samples))

		var stddev float64
		for i := uint(0); i < samples; i++ {
			tmpf := float64(sleepTime[i]) - float64(avg)
			tmpf *= tmpf
			stddev += tmpf
		}
		stddev = math.Sqrt(stddev / float64(samples))

		maxDist := uint(0)
		for i := uint(0); i < samples; i++ {
			if sleepDist(sleepTime[i], avg) > maxDist {
				maxDist = sleepDist(sleepTime[i], avg)
			}
		}

		for i := uint(0); i < samples; i++ {
			if sleepDist(sleepTime[i], avg) == maxDist {
				copy(sleepTime[i:samples-1], sleepTime[i+1:samples])
				samples--
				break
			}
		}

		if !(stddev > float64(avg)*0.01 && avg > 500) {
			break
		}
	}

	if samples < numSamples/5 {
		// system timing too unstable, assume 8ms granularity
		avg = 8000
	}

	return int(avg)
}

// CalibrateSleep measures the sleep granularity and returns it, before
// the margins the limiter adds.
func CalibrateSleep() time.Duration {
	measured := uint(measureSleepGranularity())
	sleepGranularity = measured

	if runtime.GOOS == "linux" {
		sleepGranularity += sleepGranularity
	}

	sleepGranularity += sleepGranularity * 2 / 100

	return time.Duration(measured) * time.Microsecond
}

// PreciseSleep sleeps d: the system sleep for what it can be trusted
// with, a spin for the rest.
func PreciseSleep(d time.Duration) {
	sleepTime := uint(d / time.Microsecond)
	if dump.Active() {
		return
	}

	endTime := Micros()

	endTime += uint64(sleepTime)

	if sleepTime >= sleepGranularity {
		coarse := sleepTime - sleepGranularity

		Sleep(time.Duration(coarse) * time.Microsecond)
	}

	for Micros() < endTime {
	}
}
