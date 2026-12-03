//declscope:shared // every file prints in color
package main

import "github.com/mpyw/ctxweaver/internal"

// colorOut and colorErr give the escape sequence of color, or nothing when
// stdout or stderr is not a terminal.
func colorOut(color string) string { return internal.StdoutColor(color) }
func colorErr(color string) string { return internal.StderrColor(color) }
