package main

import (
	"io"

	"github.com/charmbracelet/lipgloss"
)

// Theme roles for the stats view. Every stats render styles through the
// named roles below, never raw escapes. The colors are the terminal's own
// ANSI semantics — bold header, cyan labels, green Hits and streak, red
// Misses, magenta retention accent, faint secondary text — not a bespoke
// palette: no hex values, so every color profile (truecolor, 256, ANSI 16)
// renders the same intent, and no color-conversion layer sits between the
// theme and the bytes the terminal expects.
//
// Degradation is the library's: a theme binds a lipgloss renderer to the
// stream being rendered, which resolves that stream's TTY state, color
// profile, and NO_COLOR (non-empty, per the standard) — a pipe or captured
// writer resolves to the plain profile, a terminal to its best supported
// colors.

// theme carries the styling roles. Styles are values; construct through
// themeFor, never the zero theme.
type theme struct {
	header    lipgloss.Style
	accent    lipgloss.Style
	good      lipgloss.Style
	miss      lipgloss.Style
	retention lipgloss.Style
	muted     lipgloss.Style
}

// themeForRenderer binds the roles to a renderer.
func themeForRenderer(r *lipgloss.Renderer) theme {
	return theme{
		header:    r.NewStyle().Bold(true),
		accent:    r.NewStyle().Foreground(lipgloss.ANSIColor(6)),
		good:      r.NewStyle().Foreground(lipgloss.ANSIColor(2)),
		miss:      r.NewStyle().Foreground(lipgloss.ANSIColor(1)),
		retention: r.NewStyle().Foreground(lipgloss.ANSIColor(5)),
		muted:     r.NewStyle().Faint(true),
	}
}

// themeFor selects the styling for the stream actually being rendered:
// the renderer carries the writer, so a buffer or a cobra-captured pipe
// resolves to the plain profile — ANSI codes cannot leak into redirected
// output — and a real terminal resolves to its best color profile with
// NO_COLOR honored.
func themeFor(w io.Writer) theme {
	return themeForRenderer(lipgloss.NewRenderer(w))
}
