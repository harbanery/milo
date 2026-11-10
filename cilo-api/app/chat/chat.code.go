package chat

import "fmt"

// padSequence left-pads a number with zeros to the given width
// (1 -> "00001"), used for CB-00001 conversation codes (DROID.md).
func padSequence(value int64, width int) string {
	return fmt.Sprintf("%0*d", width, value)
}
