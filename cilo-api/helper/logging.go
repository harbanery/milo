package helper

import (
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

// GenerateSessionID returns a fresh session id for every usecase invocation
// (uuid v4 without dashes, mirroring c-access helper.GenerateSessionID).
func GenerateSessionID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")
}

// ResponseMessageLog is the structured "content" of an error log line.
type ResponseMessageLog struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MessageLog builds error log content from an HTTP status code and the
// underlying error (DROID.md: helper.MessageLog(500, err)).
func MessageLog(code int, err error) ResponseMessageLog {
	message := ""
	if err != nil {
		message = err.Error()
	}
	return ResponseMessageLog{Code: code, Message: message}
}

// FailLog builds error log content for business-rule rejections that have no
// underlying error object (e.g. "nama kategori sudah digunakan").
func FailLog(code int, message string) ResponseMessageLog {
	return ResponseMessageLog{Code: code, Message: message}
}

// LogFields builds the standard usecase log fields. This is the logrus
// equivalent of the zerolog-style chain requested in DROID.md
// (log.Info().Str("session_id", ...).Str("module", ...).Str("action", ...).Any("content", ...).Msg("")):
// logrus chains fields through WithFields instead of .Str(...).
//
// Action is "request" when a usecase starts processing input and "response"
// when it produces output: log Info for success, Error for 5xx failures, and
// Warn for 4xx business rejections. Content carries the request/response
// payload, or MessageLog/FailLog for error responses.
func LogFields(sessionID, module, action string, content any) logrus.Fields {
	return logrus.Fields{
		"session_id": sessionID,
		"module":     module,
		"action":     action,
		"content":    content,
	}
}
