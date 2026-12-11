package main

import (
	"io"
	"os"
	"runtime"
)

// win32InputOff is the reset of win32-input-mode (DECSET 9001).
const win32InputOff = "\x1b[?9001l"

// quietWin32Input turns off win32-input-mode, which tcell switches on
// blindly: Konsole answers it, with wrong virtual key codes, and tcell
// reads Esc, g and Ctrl-C as other keys. Terminals without it ignore this.
func quietWin32Input() {
	resetWin32Input(runtime.GOOS, func() (io.WriteCloser, error) {
		return os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	})
}

// resetWin32Input writes the reset to the terminal that open gives. Windows
// has no /dev/tty and its console wants the mode, so it is left alone; no
// terminal to open is no error: there is nothing to quiet.
func resetWin32Input(goos string, open func() (io.WriteCloser, error)) {
	if goos == "windows" {
		return
	}
	tty, err := open()
	if err != nil {
		return
	}
	defer func() { _ = tty.Close() }()
	_, _ = io.WriteString(tty, win32InputOff)
}
