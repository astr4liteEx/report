package cli

import (
	"image/color"
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	ckterm "github.com/astr4liteEx/chainkit/term"
)

// The terminal look: the terminal's own ANSI colours, so output follows
// the user's theme. Only terminal output is styled; records are never.

var (
	grey = lipgloss.Color("8")
	red  = lipgloss.Color("1")
	blue = lipgloss.Color("4")

	severityColors = map[string]color.Color{
		"critical": red,
		"high":     lipgloss.Color("208"), // 256-colour orange: ANSI has none
		"medium":   lipgloss.Color("3"),
		"low":      blue,
		"info":     grey,
	}
)

// Styled wraps a terminal writer: colour is dropped, and the layout kept,
// under NO_COLOR or TERM=dumb, and everything is plain when w isn't a
// terminal. lipgloss is never asked to query the terminal.
func Styled(w io.Writer) io.Writer {
	return colorprofile.NewWriter(w, os.Environ())
}

// NewStyle decides once how text on w is drawn: plain off a terminal or
// on TERM=dumb, attributes only under NO_COLOR, and colours otherwise.
func NewStyle(w io.Writer) ckterm.Style { return ckterm.DetectOS(w) }
