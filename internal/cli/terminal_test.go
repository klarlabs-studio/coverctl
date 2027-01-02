//go:build darwin || linux

package cli

import (
	"os"
	"testing"
)

// The tests of the notice replace atTerminal; this is the real one.
var realAtTerminal = atTerminal

// The notice is for a person: both what they type into and what they read must
// be a terminal.
func TestAtTerminalNeedsBothStdinAndStderr(t *testing.T) {
	tty := terminalFile(t)
	file, err := os.Create(t.TempDir() + "/file")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	stdin, stderr := os.Stdin, os.Stderr
	t.Cleanup(func() { os.Stdin, os.Stderr = stdin, stderr })
	for name, tc := range map[string]struct {
		in, errOut *os.File
		want       bool
	}{
		"both":         {tty, tty, true},
		"piped input":  {file, tty, false},
		"piped errors": {tty, file, false},
		"neither":      {file, file, false},
	} {
		os.Stdin, os.Stderr = tc.in, tc.errOut
		got := realAtTerminal()
		os.Stdin, os.Stderr = stdin, stderr
		if got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
