package main

import (
	"math"
	"time"

	"github.com/Gojaehyeon/knocker/internal/shm"
)

type Side int

const (
	SideNone Side = iota
	SideLeft
	SideRight
	SideCenter
)

func (s Side) String() string {
	switch s {
	case SideLeft:
		return "left"
	case SideRight:
		return "right"
	case SideCenter:
		return "center"
	}
	return "none"
}

type TapEvent struct {
	Time      time.Time
	Side      Side
	Amplitude float64
	XImpulse  float64
	YImpulse  float64
	ZImpulse  float64
}

// Classifier detects palmrest taps and classifies them as left/right/center.
//
// Algorithm:
//  1. High-pass filter each axis to remove gravity (alpha 0.95 ≈ 1Hz cutoff at 100Hz).
//  2. Maintain a rolling window of HP samples (default 300ms = 30 samples).
//  3. When magnitude of the current HP sample exceeds `threshold`, a candidate
//     tap is registered. A short "integration window" then begins: for the next
//     `integrateSamples` frames we accumulate signed axis impulses.
//  4. When integration ends we classify:
//     - |xImpulse| dominant → side tap, sign chooses left/right
//     - otherwise           → center (likely trackpad/keyboard)
//  5. A cooldown prevents repeat fires within `cooldown`.
type Classifier struct {
	threshold        float64 // g, minimum peak magnitude
	lateralThreshold float64 // g·samples, minimum |xImpulse| for a side tap
	cooldown         time.Duration
	integrateSamples int
	flipX            bool // swap left/right if accelerometer mounted mirrored

	// Observer is called once per processed sample (after HP filtering) when set.
	// Used by the GUI to stream live waveform data.
	Observer func(hp [3]float64, mag float64)

	// HP filter state
	hpAlpha   float64
	hpPrevRaw [3]float64
	hpPrevOut [3]float64
	hpReady   bool

	// Integration state
	integrating bool
	intLeft     int
	intX, intY  float64
	intZ        float64
	peakMag     float64

	lastFire time.Time
}

type ClassifierConfig struct {
	Threshold        float64
	LateralThreshold float64
	Cooldown         time.Duration
	IntegrateMs      int
	FlipX            bool
}

func NewClassifier(cfg ClassifierConfig) *Classifier {
	ms := cfg.IntegrateMs
	if ms <= 0 {
		ms = 150
	}
	return &Classifier{
		threshold:        cfg.Threshold,
		lateralThreshold: cfg.LateralThreshold,
		cooldown:         cfg.Cooldown,
		integrateSamples: ms / 10, // 100Hz sample rate
		flipX:            cfg.FlipX,
		hpAlpha:          0.95,
	}
}

// Process feeds one accel sample (g). Returns non-nil TapEvent when a tap is classified.
func (c *Classifier) Process(s shm.Sample, now time.Time) *TapEvent {
	if !c.hpReady {
		c.hpPrevRaw = [3]float64{s.X, s.Y, s.Z}
		c.hpReady = true
		return nil
	}

	a := c.hpAlpha
	hx := a * (c.hpPrevOut[0] + s.X - c.hpPrevRaw[0])
	hy := a * (c.hpPrevOut[1] + s.Y - c.hpPrevRaw[1])
	hz := a * (c.hpPrevOut[2] + s.Z - c.hpPrevRaw[2])
	c.hpPrevRaw = [3]float64{s.X, s.Y, s.Z}
	c.hpPrevOut = [3]float64{hx, hy, hz}

	mag := math.Sqrt(hx*hx + hy*hy + hz*hz)

	if c.Observer != nil {
		c.Observer([3]float64{hx, hy, hz}, mag)
	}

	// Integration window active: accumulate impulses.
	if c.integrating {
		c.intX += hx
		c.intY += hy
		c.intZ += hz
		if mag > c.peakMag {
			c.peakMag = mag
		}
		c.intLeft--
		if c.intLeft > 0 {
			return nil
		}
		ev := c.finishIntegration(now)
		c.integrating = false
		return ev
	}

	// Cooldown gate.
	if now.Sub(c.lastFire) < c.cooldown {
		return nil
	}

	// Trigger check.
	if mag < c.threshold {
		return nil
	}

	// Start integration window, seeded with the current sample.
	c.integrating = true
	c.intLeft = c.integrateSamples
	c.intX = hx
	c.intY = hy
	c.intZ = hz
	c.peakMag = mag
	return nil
}

// SetThreshold adjusts the peak magnitude threshold at runtime.
func (c *Classifier) SetThreshold(v float64)        { c.threshold = v }
func (c *Classifier) SetLateralThreshold(v float64) { c.lateralThreshold = v }
func (c *Classifier) SetFlipX(v bool)               { c.flipX = v }
func (c *Classifier) SetCooldown(d time.Duration)   { c.cooldown = d }

func (c *Classifier) finishIntegration(now time.Time) *TapEvent {
	c.lastFire = now

	xImp := c.intX
	if c.flipX {
		xImp = -xImp
	}
	absX := math.Abs(xImp)
	absZ := math.Abs(c.intZ)

	ev := &TapEvent{
		Time:      now,
		Amplitude: c.peakMag,
		XImpulse:  xImp,
		YImpulse:  c.intY,
		ZImpulse:  c.intZ,
	}

	// Side tap heuristic:
	//   - X impulse exceeds lateral threshold
	//   - X not drowned by vertical component (Z)
	if absX > c.lateralThreshold && absX*2 > absZ {
		if xImp > 0 {
			ev.Side = SideRight
		} else {
			ev.Side = SideLeft
		}
	} else {
		ev.Side = SideCenter
	}
	return ev
}
