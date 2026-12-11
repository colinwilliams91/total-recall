package main

import (
	"io"
	"os"

	"golang.org/x/term"
)

// Theme palette for the stats view — seeded from design-kit v1 (truecolor).
// This file is the single swap point for the future design-kit: every
// stats render goes through the named roles below, never raw escapes.
//
// Roles in use (v1):
//
//	header    Antique Gold  #E6A51F  + bold
//	accent    Electric Teal #25C7AE  — labels ("Streak:", "Answered", …)
//	good      Terminal Green #3AD18B — Hit counts, streak numbers
//	miss      Alert Red     #D65A42  — Miss counts
//	retention Neon Magenta  #F02D79  — the Retention line's accent
//	muted     Muted Text    #A3A68E  — secondary numbers, separators
//
// Reserved (documented, unused in v1): Parchment #F1DCA4 (body text),
// Muted Gold #B8863B, Deep Forest #102A24, Circuit Gray #65766F, and Void
// #071311 — Void is a background role (`48;2;…`) held for a full-screen UI,
// never stats stdout.
//
// Degradation: when the output stream is not a TTY or NO_COLOR is set,
// every role degrades to plain text (no ANSI sequences at all).

// theme carries the escape sequences for the palette's named roles. A plain
// theme has empty sequences everywhere except reset ("").
type theme struct {
	header    string
	accent    string
	good      string
	miss      string
	retention string
	muted     string
	reset     string
}

// colorizedTheme returns the truecolor palette roles.
func colorizedTheme() theme {
	return theme{
		header:    "\033[1m\033[38;2;230;165;31m",
		accent:    "\033[38;2;37;199;174m",
		good:      "\033[38;2;58;209;139m",
		miss:      "\033[38;2;214;90;66m",
		retention: "\033[38;2;240;45;121m",
		muted:     "\033[38;2;163;166;142m",
		reset:     "\033[0m",
	}
}

// plainTheme returns the escape-free palette used when color is off.
func plainTheme() theme {
	return theme{
		header:    "",
		accent:    "",
		good:      "",
		miss:      "",
		retention: "",
		muted:     "",
		reset:     "",
	}
}

// selectTheme picks the palette for a stream: the non-TTY check first, then
// NO_COLOR — either way the output is escape-free plain text.
func selectTheme(isTTY bool) theme {
	if !isTTY || os.Getenv("NO_COLOR") != "" {
		return plainTheme()
	}
	return colorizedTheme()
}

// themeFor selects the palette for the stream actually being rendered: a
// writer that is not a terminal file (a bytes.Buffer, a cobra-captured
// pipe) never colorizes, so ANSI codes cannot leak into redirected output
// — NO_COLOR then governs only the real terminal case.
func themeFor(w io.Writer) theme {
	if f, ok := w.(*os.File); ok {
		return selectTheme(term.IsTerminal(int(f.Fd())))
	}
	return selectTheme(false)
}
