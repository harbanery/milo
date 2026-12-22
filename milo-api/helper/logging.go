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
// when it produces output. Content carries the request/response payload, or
// MessageLog/FailLog for error responses.
//
// Level rules (DROID.md fix-list "logger logrus" #3 — they apply to EVERY
// structured log, including config/bootstrap, middleware, helpers, and the
// ingest worker):
//   - Info    = success: the response (or step) completed.
//   - Error   = failed: the response did not succeed and the flow STOPS
//     (4xx business rejections and 5xx failures alike — a rejected request
//     is a failed request, never a warning).
//   - Warn    = degraded but continuing: the step did not fully succeed yet
//     the flow keeps going (e.g. embedding failed so the search falls back
//     to keyword matching; quick-chat chips failed to load so the answer
//     ships without them).
//   - Debug   = verbose progress detail not needed in normal operation.
//
// Starting/boot steps count as "request" (DROID.md: "starting juga termasuk
// request") and their completion as "response".
func LogFields(sessionID, module, action string, content any) logrus.Fields {
	return logrus.Fields{
		"session_id": sessionID,
		"module":     module,
		"action":     action,
		"content":    content,
	}
}
