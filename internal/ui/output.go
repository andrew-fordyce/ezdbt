// Package ui is how things are shown to and asked of the person running ezdbt: coloured output,
// tables, prompts and ID selection, and rendering a dbt command for display. Nothing here runs dbt.
package ui

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// UseColor turns coloured output on; main sets it once the terminal is known to support colour.
var UseColor bool

// PowerShell's console colour names mapped to ANSI codes. As in PowerShell, plain names like
// "Red" are the bright variants and "Gray"/"DarkGray" are the two greys.
var ansi = map[string]string{
	"Gray": "37", "DarkGray": "90", "Red": "91", "Green": "92",
	"Yellow": "93", "Blue": "94", "Magenta": "95", "Cyan": "96",
}

func Paint(color, s string) string {
	code, ok := ansi[color]
	if !UseColor || !ok {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func Say(color, s string)       { fmt.Println(Paint(color, s)) }
func SayInline(color, s string) { fmt.Print(Paint(color, s)) }

// Pad right-pads s with spaces to the given width, counting characters rather than bytes.
func Pad(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

// Fail prints the standard red error (plus any guidance lines) and stops with exit code 1.
func Fail(msg string, guidance ...string) {
	fmt.Println()
	Say("Red", msg)
	for _, line := range guidance {
		fmt.Println(line)
	}
	fmt.Println()
	os.Exit(1)
}

// DisplayCommand renders a dbt command the way it is shown to the person: arguments containing
// whitespace are wrapped in single quotes (PowerShell style).
func DisplayCommand(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \t\r\n") {
			a = "'" + strings.ReplaceAll(a, "'", "''") + "'"
		}
		parts[i] = a
	}
	return "dbt " + strings.Join(parts, " ")
}
