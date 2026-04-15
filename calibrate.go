package main

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/Gojaehyeon/knocker/internal/shm"
)

// RunCalibration walks the user through 5 left + 5 right taps, learning the
// axis sign and reasonable thresholds, then prints a YAML snippet to paste
// into config.yaml.
func RunCalibration(ctx context.Context, cfg *Config, ring *shm.RingBuffer) {
	fmt.Println("=== knocker calibration ===")
	fmt.Println("you will tap the LEFT palmrest 5 times, then the RIGHT palmrest 5 times.")
	fmt.Println("tap firmly with one finger just left/right of the trackpad.")
	fmt.Print("press ENTER when ready... ")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')

	leftSamples := collect(ctx, ring, "LEFT", 5)
	if ctx.Err() != nil {
		return
	}
	rightSamples := collect(ctx, ring, "RIGHT", 5)
	if ctx.Err() != nil {
		return
	}

	if len(leftSamples) == 0 || len(rightSamples) == 0 {
		fmt.Println("calibration aborted: not enough taps captured.")
		return
	}

	leftX := mean(leftSamples)
	rightX := mean(rightSamples)
	fmt.Printf("\n  left  avg xImpulse = %+.3f\n", leftX)
	fmt.Printf("  right avg xImpulse = %+.3f\n", rightX)

	if math.Abs(leftX-rightX) < 0.02 {
		fmt.Println("\n⚠️  very small separation — taps may be hard to distinguish on this machine.")
	}

	// Decide flipX so that leftX is negative and rightX is positive.
	flipX := leftX > rightX

	// Suggest a lateral threshold = halfway between 0 and the weaker side.
	weaker := math.Min(math.Abs(leftX), math.Abs(rightX))
	lateral := weaker * 0.5
	if lateral < 0.02 {
		lateral = 0.02
	}

	fmt.Println("\n# paste this into ~/.config/knocker/config.yaml:")
	fmt.Println(strings.Repeat("-", 40))
	fmt.Printf("lateral_threshold: %.3f\n", lateral)
	fmt.Printf("flip_x: %v\n", flipX)
	fmt.Println(strings.Repeat("-", 40))
}

func collect(ctx context.Context, ring *shm.RingBuffer, label string, n int) []float64 {
	cls := NewClassifier(ClassifierConfig{
		Threshold:        0.10,
		LateralThreshold: 0.0, // classify everything as side so we see impulses
		Cooldown:         350 * time.Millisecond,
		IntegrateMs:      150,
	})

	fmt.Printf("\ntap the %s palmrest %d times.\n", label, n)
	captured := make([]float64, 0, n)

	var lastTotal uint64
	ticker := time.NewTicker(8 * time.Millisecond)
	defer ticker.Stop()

	for len(captured) < n {
		select {
		case <-ctx.Done():
			return captured
		case <-ticker.C:
		}
		samples, newTotal := ring.ReadNew(lastTotal, shm.AccelScale)
		lastTotal = newTotal
		now := time.Now()
		for _, s := range samples {
			ev := cls.Process(s, now)
			if ev == nil {
				continue
			}
			captured = append(captured, ev.XImpulse)
			fmt.Printf("  %s tap %d/%d  xImpulse=%+.3f  amp=%.3fg\n",
				label, len(captured), n, ev.XImpulse, ev.Amplitude)
			if len(captured) >= n {
				break
			}
		}
	}
	return captured
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, v := range xs {
		s += v
	}
	return s / float64(len(xs))
}
