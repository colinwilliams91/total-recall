package main

// The init splash: a retro BIOS-style boot experience that doubles as the
// command's progress output. The header types out for the brand moment; each
// real init step (PATH check, privacy choice, AI provider, config write,
// autostart, recall loop) then renders as a boot line the moment it
// completes, so the gag is honest reporting rather than fiction. Lines print
// sequentially with no cursor control — conhost-safe — and every reveal pause
// is a package var tests zero out, keeping the suite sleep-free.

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Reveal pacing for the typewriter header and the animated dot leaders.
// Package vars so tests can zero them (same stub pattern as osExit).
var (
	typeDelay = 8 * time.Millisecond
	dotDelay  = 18 * time.Millisecond
)

// Boot lines fill their dot leader up to this column, so every status lands
// at the same offset regardless of label length.
const bootStatusColumn = 36

// writeSplashHeader types out the BIOS header with the running build's
// version, then a rule wide enough to underline it.
func writeSplashHeader(w io.Writer, version string) {
	header := fmt.Sprintf("*** TOTAL RECALL %s :: MEMORY SYSTEMS ***", version)
	typeOut(w, "  "+header+"\n")
	rule := bootStatusColumn + 2
	if under := len(header) - 2; under > rule {
		rule = under
	}
	_, _ = fmt.Fprint(w, "  "+strings.Repeat("-", rule)+"\n")
}

// writeBootStep renders one completed init step: the label immediately,
// then a dot leader that reveals dot by dot, then the status. Labels longer
// than the leader slot still get a single dot so the status never abuts.
func writeBootStep(w io.Writer, label, status string) {
	_, _ = fmt.Fprint(w, "  "+label)
	dots := bootStatusColumn - (len(label) + 2)
	if dots < 1 {
		dots = 1
	}
	for range dots {
		_, _ = fmt.Fprint(w, ".")
		time.Sleep(dotDelay)
	}
	fmt.Fprintf(w, " %s\n", status)
}

// typeOut writes the string rune by rune with a small pause between them,
// giving the header its terminal-boot reveal.
func typeOut(w io.Writer, s string) {
	for _, r := range s {
		_, _ = fmt.Fprint(w, string(r))
		time.Sleep(typeDelay)
	}
}
