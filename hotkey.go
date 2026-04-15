package main

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#include <CoreGraphics/CoreGraphics.h>

static void knocker_post_key(uint16_t keycode, uint64_t flags) {
    CGEventRef down = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)keycode, true);
    CGEventRef up   = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)keycode, false);
    if (down) {
        CGEventSetFlags(down, (CGEventFlags)flags);
        CGEventPost(kCGHIDEventTap, down);
        CFRelease(down);
    }
    if (up) {
        CGEventSetFlags(up, (CGEventFlags)flags);
        CGEventPost(kCGHIDEventTap, up);
        CFRelease(up);
    }
}
*/
import "C"

import (
	"fmt"
	"os/exec"
	"strings"
)

// CGEventFlags masks (from CoreGraphics/CGEventTypes.h).
const (
	flagMaskShift   uint64 = 0x00020000
	flagMaskControl uint64 = 0x00040000
	flagMaskAlt     uint64 = 0x00080000
	flagMaskCmd     uint64 = 0x00100000
	flagMaskFn      uint64 = 0x00800000
)

// Carbon virtual keycodes (kVK_*).
var keyCodes = map[string]uint16{
	"a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7,
	"c": 8, "v": 9, "b": 11, "q": 12, "w": 13, "e": 14, "r": 15,
	"y": 16, "t": 17, "1": 18, "2": 19, "3": 20, "4": 21, "6": 22,
	"5": 23, "=": 24, "9": 25, "7": 26, "-": 27, "8": 28, "0": 29,
	"]": 30, "o": 31, "u": 32, "[": 33, "i": 34, "p": 35, "l": 37,
	"j": 38, "'": 39, "k": 40, ";": 41, "\\": 42, ",": 43, "/": 44,
	"n": 45, "m": 46, ".": 47,
	"return": 36, "enter": 36, "tab": 48, "space": 49, "`": 50,
	"delete": 51, "backspace": 51, "escape": 53, "esc": 53,
	"left": 123, "right": 124, "down": 125, "up": 126,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97,
	"f7": 98, "f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121,
}

// PostKeystroke sends a synthetic key-down/up pair for a key combo like
// ["cmd", "tab"] or ["ctrl", "shift", "4"].
func PostKeystroke(keys []string) error {
	var flags uint64
	mainKey := ""
	for _, k := range keys {
		lk := strings.ToLower(strings.TrimSpace(k))
		switch lk {
		case "cmd", "command", "meta", "super":
			flags |= flagMaskCmd
		case "shift":
			flags |= flagMaskShift
		case "alt", "option", "opt":
			flags |= flagMaskAlt
		case "ctrl", "control":
			flags |= flagMaskControl
		case "fn":
			flags |= flagMaskFn
		case "":
			// skip blanks
		default:
			mainKey = lk
		}
	}
	if mainKey == "" {
		return fmt.Errorf("no main key in combo %v", keys)
	}
	code, ok := keyCodes[mainKey]
	if !ok {
		return fmt.Errorf("unknown key %q", mainKey)
	}
	C.knocker_post_key(C.uint16_t(code), C.uint64_t(flags))
	return nil
}

// RunShell runs a shell command (bash -c). Runs in a goroutine so slow
// commands never block the detection loop.
func RunShell(cmd string) error {
	c := exec.Command("/bin/bash", "-c", cmd)
	return c.Start()
}
