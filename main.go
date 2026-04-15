package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Gojaehyeon/knocker/internal/sensor"
	"github.com/Gojaehyeon/knocker/internal/shm"
)

var (
	fConfig    = flag.String("config", "", "path to config.yaml (default: ~/.config/knocker/config.yaml)")
	fCalibrate = flag.Bool("calibrate", false, "interactive calibration mode")
	fVerbose   = flag.Bool("v", false, "verbose: print every tap event")
	fDryRun    = flag.Bool("dry-run", false, "detect and log taps but do not fire actions")
	fGUI       = flag.Bool("gui", false, "start the browser GUI on http://localhost:8765 (implies --dry-run unless --fire is set)")
	fGUIAddr   = flag.String("gui-addr", "127.0.0.1:8765", "address for the GUI HTTP server")
	fFire      = flag.Bool("fire", false, "with --gui: actually fire actions (default is dry-run in GUI mode)")
	fMock      = flag.Bool("mock", false, "use a synthetic sensor (no IOKit, no sudo) — for testing the GUI stack")
)

// guiBusPtr lets handleEvent push events into the GUI bus when --gui is on.
var guiBusPtr *guiBus

func main() {
	flag.Parse()

	if !*fMock && os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "knocker: requires root for IOKit HID access → sudo knocker")
		fmt.Fprintln(os.Stderr, "         (or pass --mock to test the UI with a synthetic sensor)")
		os.Exit(1)
	}

	cfg, err := LoadConfig(*fConfig)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *fVerbose {
		cfg.Verbose = true
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	accelRing, err := shm.CreateRing(shm.NameAccel)
	if err != nil {
		log.Fatalf("accel shm: %v", err)
	}
	defer accelRing.Close()
	defer accelRing.Unlink()

	gyroRing, err := shm.CreateRing(shm.NameGyro)
	if err != nil {
		log.Fatalf("gyro shm: %v", err)
	}
	defer gyroRing.Close()
	defer gyroRing.Unlink()

	sensorErrCh := make(chan error, 1)
	if *fMock {
		fmt.Println("knocker: running with synthetic sensor (--mock)")
		go runMockSensor(accelRing)
	} else {
		go func() {
			if err := sensor.Run(sensor.Config{
				AccelRing: accelRing,
				GyroRing:  gyroRing,
			}); err != nil {
				sensorErrCh <- err
			}
		}()
	}

	// Give the sensor a moment to wake up and start producing data.
	time.Sleep(250 * time.Millisecond)

	if *fCalibrate {
		RunCalibration(ctx, cfg, accelRing)
		return
	}

	// GUI mode implies dry-run unless --fire is passed explicitly.
	if *fGUI && !*fFire {
		*fDryRun = true
	}

	runDetectLoop(ctx, cfg, accelRing, sensorErrCh)
}

func runDetectLoop(ctx context.Context, cfg *Config, ring *shm.RingBuffer, sensorErrCh <-chan error) {
	cls := NewClassifier(ClassifierConfig{
		Threshold:        cfg.Sensitivity,
		LateralThreshold: cfg.LateralThreshold,
		Cooldown:         cfg.Cooldown(),
		IntegrateMs:      cfg.IntegrateMs,
		FlipX:            cfg.FlipX,
	})

	fmt.Printf("knocker: listening (sensitivity=%.2fg lateral=%.2f cooldown=%dms)\n",
		cfg.Sensitivity, cfg.LateralThreshold, cfg.CooldownMs)
	fmt.Println("  tap LEFT palmrest or RIGHT palmrest. ctrl-c to quit.")

	if *fGUI {
		guiBusPtr = newGuiBus(cls, cfg)
		cls.Observer = guiBusPtr.pushSample
		startGUIServer(*fGUIAddr, guiBusPtr)
		fmt.Printf("  open http://%s/ in your browser.\n", *fGUIAddr)
	}

	ticker := time.NewTicker(8 * time.Millisecond)
	defer ticker.Stop()

	var lastTotal uint64
	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nbye!")
			return
		case err := <-sensorErrCh:
			log.Fatalf("sensor worker: %v", err)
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
			fired := handleEvent(cfg, ev)
			if guiBusPtr != nil {
				guiBusPtr.pushEvent(ev, fired)
			}
		}
	}
}

// handleEvent runs the configured action for the event. Returns true if
// anything was actually fired (i.e. not suppressed by dry-run / ignore).
func handleEvent(cfg *Config, ev *TapEvent) bool {
	if cfg.Verbose {
		fmt.Printf("[%s] tap side=%s amp=%.3fg xI=%+.3f yI=%+.3f zI=%+.3f\n",
			ev.Time.Format("15:04:05.000"), ev.Side, ev.Amplitude,
			ev.XImpulse, ev.YImpulse, ev.ZImpulse)
	}
	if ev.Side == SideCenter && cfg.IgnoreCenter {
		return false
	}
	if *fDryRun {
		return false
	}

	var act *Action
	switch ev.Side {
	case SideLeft:
		act = cfg.Left
	case SideRight:
		act = cfg.Right
	case SideCenter:
		act = cfg.Center
	}
	if act == nil {
		return false
	}
	fired := false
	if len(act.Keys) > 0 {
		if err := PostKeystroke(act.Keys); err != nil {
			log.Printf("keystroke error: %v", err)
		} else {
			fired = true
		}
	}
	if act.Shell != "" {
		if err := RunShell(act.Shell); err != nil {
			log.Printf("shell error: %v", err)
		} else {
			fired = true
		}
	}
	return fired
}
