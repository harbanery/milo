package helper

import (
	"bytes"
	"errors"
)

// errEmptyText signals that a text file contained no usable content.
var errEmptyText = errors.New("txt: file is empty")

// ParseTXT returns the plain text as-is, only stripping a UTF-8 BOM and
// normalizing CRLF/CR line endings to LF.
func ParseTXT(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	if len(bytes.TrimSpace(data)) == 0 {
		return "", errEmptyText
	}
	return string(data), nil
}
