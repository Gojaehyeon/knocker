package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed gui.html
var guiHTML []byte

// guiSample is one HP-filtered accel sample, stored in the bus ring buffer.
type guiSample struct {
	T   float64 `json:"t"`         // seconds since start
	HX  float64 `json:"hx"`        // high-pass x (g)
	HY  float64 `json:"hy"`
	HZ  float64 `json:"hz"`
	Mag float64 `json:"m"`
}

type guiEvent struct {
	T         float64 `json:"t"`
	Side      string  `json:"side"`
	Amplitude float64 `json:"amp"`
	XImpulse  float64 `json:"xi"`
	YImpulse  float64 `json:"yi"`
	ZImpulse  float64 `json:"zi"`
	Fired     bool    `json:"fired"` // true if an action was triggered
}

// guiBus is a concurrency-safe ring buffer of recent samples + events,
// plus live-editable tuning. Consumed by the SSE stream.
type guiBus struct {
	mu        sync.Mutex
	cls       *Classifier
	cfg       *Config
	startTime time.Time

	samples    []guiSample // ring buffer
	sampleCap  int
	sampleHead int

	events    []guiEvent
	eventCap  int
	eventHead int
	eventLen  int
}

func newGuiBus(cls *Classifier, cfg *Config) *guiBus {
	return &guiBus{
		cls:       cls,
		cfg:       cfg,
		startTime: time.Now(),
		samples:   make([]guiSample, 600), // ~6s @ 100Hz
		sampleCap: 600,
		events:    make([]guiEvent, 50),
		eventCap:  50,
	}
}

func (b *guiBus) pushSample(hp [3]float64, mag float64) {
	b.mu.Lock()
	t := time.Since(b.startTime).Seconds()
	b.samples[b.sampleHead] = guiSample{T: t, HX: hp[0], HY: hp[1], HZ: hp[2], Mag: mag}
	b.sampleHead = (b.sampleHead + 1) % b.sampleCap
	b.mu.Unlock()
}

func (b *guiBus) pushEvent(ev *TapEvent, fired bool) {
	b.mu.Lock()
	b.events[b.eventHead] = guiEvent{
		T:         ev.Time.Sub(b.startTime).Seconds(),
		Side:      ev.Side.String(),
		Amplitude: ev.Amplitude,
		XImpulse:  ev.XImpulse,
		YImpulse:  ev.YImpulse,
		ZImpulse:  ev.ZImpulse,
		Fired:     fired,
	}
	b.eventHead = (b.eventHead + 1) % b.eventCap
	if b.eventLen < b.eventCap {
		b.eventLen++
	}
	b.mu.Unlock()
}

// snapshot returns an ordered copy of the samples + events for JSON marshal.
func (b *guiBus) snapshot() map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Ordered samples — oldest first.
	orderedSamples := make([]guiSample, 0, b.sampleCap)
	for i := range b.sampleCap {
		idx := (b.sampleHead + i) % b.sampleCap
		s := b.samples[idx]
		if s.T == 0 && s.Mag == 0 {
			continue // unfilled slot
		}
		orderedSamples = append(orderedSamples, s)
	}

	// Ordered events — oldest first.
	orderedEvents := make([]guiEvent, 0, b.eventLen)
	for i := range b.eventLen {
		idx := (b.eventHead - b.eventLen + i + b.eventCap) % b.eventCap
		orderedEvents = append(orderedEvents, b.events[idx])
	}

	return map[string]any{
		"samples": orderedSamples,
		"events":  orderedEvents,
		"cfg": map[string]any{
			"sensitivity":       b.cfg.Sensitivity,
			"lateral_threshold": b.cfg.LateralThreshold,
			"cooldown_ms":       b.cfg.CooldownMs,
			"flip_x":            b.cfg.FlipX,
			"ignore_center":     b.cfg.IgnoreCenter,
			"dry_run":           *fDryRun,
		},
	}
}

type configPatch struct {
	Sensitivity      *float64 `json:"sensitivity,omitempty"`
	LateralThreshold *float64 `json:"lateral_threshold,omitempty"`
	CooldownMs       *int     `json:"cooldown_ms,omitempty"`
	FlipX            *bool    `json:"flip_x,omitempty"`
	IgnoreCenter     *bool    `json:"ignore_center,omitempty"`
	DryRun           *bool    `json:"dry_run,omitempty"`
}

func (b *guiBus) applyPatch(p configPatch) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if p.Sensitivity != nil {
		b.cfg.Sensitivity = *p.Sensitivity
		b.cls.SetThreshold(*p.Sensitivity)
	}
	if p.LateralThreshold != nil {
		b.cfg.LateralThreshold = *p.LateralThreshold
		b.cls.SetLateralThreshold(*p.LateralThreshold)
	}
	if p.CooldownMs != nil {
		b.cfg.CooldownMs = *p.CooldownMs
		b.cls.SetCooldown(time.Duration(*p.CooldownMs) * time.Millisecond)
	}
	if p.FlipX != nil {
		b.cfg.FlipX = *p.FlipX
		b.cls.SetFlipX(*p.FlipX)
	}
	if p.IgnoreCenter != nil {
		b.cfg.IgnoreCenter = *p.IgnoreCenter
	}
	if p.DryRun != nil {
		*fDryRun = *p.DryRun
	}
}

// startGUIServer starts the HTTP server on the given addr.
func startGUIServer(addr string, bus *guiBus) {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(guiHTML)
	})

	// /state returns a single JSON snapshot (for polling clients like the
	// Swift menu bar app that don't speak SSE).
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		json.NewEncoder(w).Encode(bus.snapshot())
	})

	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		ticker := time.NewTicker(33 * time.Millisecond) // ~30fps
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
			}
			snap := bus.snapshot()
			data, err := json.Marshal(snap)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	})

	mux.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		var p configPatch
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		bus.applyPatch(p)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("/test-fire", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		side := strings.ToLower(r.URL.Query().Get("side"))
		fakeEv := &TapEvent{Time: time.Now(), Amplitude: 0.5}
		switch side {
		case "left":
			fakeEv.Side = SideLeft
		case "right":
			fakeEv.Side = SideRight
		default:
			http.Error(w, "side must be left|right", http.StatusBadRequest)
			return
		}
		handleEvent(bus.cfg, fakeEv)
		bus.pushEvent(fakeEv, !*fDryRun)
		w.WriteHeader(http.StatusNoContent)
	})

	log.Printf("GUI server listening on http://%s/", addr)
	go func() {
		if err := http.ListenAndServe(addr, mux); err != nil {
			log.Printf("gui server: %v", err)
		}
	}()
}
