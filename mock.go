package main

import (
	"math"
	"math/rand"
	"time"

	"github.com/Gojaehyeon/knocker/internal/shm"
)

// runMockSensor writes synthetic accel samples into the ring at ~100 Hz.
// Every `tapEvery` it injects a scripted tap (alternating left/right) so the
// classifier and GUI have live events to show without real hardware.
func runMockSensor(ring *shm.RingBuffer) {
	const fs = 100
	tapEvery := 3 * time.Second
	lastTap := time.Now()
	tickCount := 0
	alt := false

	ticker := time.NewTicker(time.Second / fs)
	defer ticker.Stop()

	for range ticker.C {
		tickCount++

		// Baseline: gravity (~1g on Z) plus small noise.
		nx := (rand.Float64() - 0.5) * 0.01
		ny := (rand.Float64() - 0.5) * 0.01
		nz := 1.0 + (rand.Float64()-0.5)*0.01

		// Inject a scripted tap: 3-sample impulse on X with opposite sign each cycle.
		if time.Since(lastTap) > tapEvery {
			lastTap = time.Now()
			alt = !alt
			sign := 1.0
			if alt {
				sign = -1.0
			}
			for i := range 3 {
				amp := 0.35 * math.Exp(-float64(i)*0.5)
				writeRaw(ring, sign*amp+nx, ny, nz)
				time.Sleep(time.Second / fs)
			}
			continue
		}

		writeRaw(ring, nx, ny, nz)
	}
}

// writeRaw converts g values to Q16 raw int32 and pushes to the ring.
func writeRaw(ring *shm.RingBuffer, x, y, z float64) {
	ring.WriteSample(
		int32(x*shm.AccelScale),
		int32(y*shm.AccelScale),
		int32(z*shm.AccelScale),
	)
}
