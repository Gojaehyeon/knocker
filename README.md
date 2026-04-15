# knocker

Tap the palmrest of your Apple Silicon MacBook to fire hotkeys. A Knock clone built on the undocumented AppleSPU HID accelerometer (Bosch BMI286 IMU).

> **Requires**: Apple Silicon MacBook (M2+ or M1 Pro SKU), macOS, `sudo`.
> Will not work on Intel Macs, Mac Studio, or vanilla M1 — there is no MEMS IMU on the SPU on those.

## What it does

- Reads raw accelerometer at ~100 Hz via `AppleSPUHIDDevice` (IOKit HID, no CGO for the sensor path — uses purego).
- High-pass filters each axis, integrates a ~150 ms impulse window around every peak, and classifies it as **left**, **right**, or **center** based on the X-axis impulse sign and magnitude.
- Fires a configurable hotkey (via `CGEventPost`) or shell command per side.

## Install

```bash
git clone <this repo>
cd knocker
go mod tidy
go build -o knocker .
sudo cp knocker /usr/local/bin/
mkdir -p ~/.config/knocker
cp config.example.yaml ~/.config/knocker/config.yaml
```

## Usage

### Browser GUI (easiest way to test)

```bash
sudo /usr/local/bin/knocker --gui
# then open http://localhost:8765 in your browser
```

The GUI shows a live 3-axis waveform, a color LED that flashes on each
detected tap (blue=left, pink=right, green=center), the recent tap log with
per-axis impulse values, and **live sliders** for sensitivity, lateral
threshold, and cooldown. Flipping `flip_x` from the UI swaps left/right
instantly. Two "test fire" buttons let you confirm your hotkey binding
without tapping the laptop.

`--gui` implies `--dry-run` (detects and visualizes but does not fire
hotkeys). Pass `--gui --fire` to actually trigger actions while the GUI is
running.

### CLI

```bash
# calibrate first — learns your axis orientation and tap strength
sudo /usr/local/bin/knocker --calibrate

# paste the printed lateral_threshold + flip_x into ~/.config/knocker/config.yaml

# run
sudo /usr/local/bin/knocker

# verbose mode to see every tap
sudo /usr/local/bin/knocker -v

# dry-run: detect and log, but don't fire any hotkey
sudo /usr/local/bin/knocker -v --dry-run
```

## Auto-start at login

See `com.user.knocker.plist`. Drop it into `/Library/LaunchDaemons/`:

```bash
sudo cp com.user.knocker.plist /Library/LaunchDaemons/
sudo launchctl load /Library/LaunchDaemons/com.user.knocker.plist
```

To stop:

```bash
sudo launchctl unload /Library/LaunchDaemons/com.user.knocker.plist
```

## Config

`~/.config/knocker/config.yaml`:

```yaml
sensitivity: 0.18
lateral_threshold: 0.05
cooldown_ms: 450
integrate_ms: 150
flip_x: false
ignore_center: true

left:
  keys: [cmd, left]
right:
  keys: [cmd, right]
```

### Key names

Modifiers: `cmd` / `shift` / `alt` (aka `option`) / `ctrl` / `fn`.
Main keys: `a..z`, `0..9`, `tab`, `space`, `return`, `escape`, `left/right/up/down`, `f1..f12`, `home`, `end`, `pageup`, `pagedown`, common punctuation.

Example actions:

```yaml
left:
  keys: [cmd, tab]              # app switcher
right:
  shell: "open -a 'Mission Control'"
```

## Tuning

Run `--calibrate` after any change in sitting position, laptop location, or dock.
If you get too many false positives:

- raise `sensitivity` (0.25, 0.30)
- raise `lateral_threshold` (0.08, 0.10)
- lengthen `cooldown_ms` (600)

If taps are missed:

- lower `sensitivity` (0.12)
- shorten `cooldown_ms` (300)

## Architecture

```
internal/sensor/   # IOKit HID → raw IMU reports (purego, no CGO)
internal/shm/      # POSIX shared-memory ring buffer between callback and loop
classifier.go      # HP filter + peak trigger + impulse integration → L/R/center
hotkey.go          # CGEventPost via small cgo shim (CoreGraphics)
config.go          # YAML loader
calibrate.go       # interactive calibration
main.go            # wires it all up
```

The sensor runs in its own OS-locked goroutine driving CFRunLoop; callbacks drop samples into a lock-free ring buffer. The main loop polls the ring every 8ms and feeds samples to the classifier.

## Credits

- Sensor path vendored from [taigrr/apple-silicon-accelerometer](https://github.com/taigrr/apple-silicon-accelerometer) (MIT), itself a Go port of [olvvier/apple-silicon-accelerometer](https://github.com/olvvier/apple-silicon-accelerometer).
- Inspired by [Knock](https://tryknock.app/).

## Caveats

- **Requires sudo** — IOKit HID access is not sandbox-friendly, so App Store distribution is not possible.
- **Undocumented API** — Apple may change or remove `AppleSPUHIDDevice` in any macOS update.
- **Per-model accuracy varies** — the exact X-axis sign + magnitude depend on where the IMU sits relative to your chassis. Always `--calibrate` after installing.

MIT.
