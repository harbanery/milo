package helper

import (
	"errors"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
)

// Response is the standard API envelope (api-mobile.md): {"status":
// "success"|"error", "message", "data"}. Error payloads carry an empty
// array in data, success payloads carry the endpoint payload (optionally
// with an envelope-level meta for non-chat paginated endpoints).
type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	Meta    any    `json:"meta,omitempty"`
}

const statusSuccess = "success"
const statusError = "error"

func OK(c *fiber.Ctx, message string, data any) error {
	return c.Status(fiber.StatusOK).JSON(Response{
		Status:  statusSuccess,
		Message: message,
		Data:    data,
	})
}

func OKWithMeta(c *fiber.Ctx, message string, data any, meta any) error {
	return c.Status(fiber.StatusOK).JSON(Response{
		Status:  statusSuccess,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

func Created(c *fiber.Ctx, message string, data any) error {
	return c.Status(fiber.StatusCreated).JSON(Response{
		Status:  statusSuccess,
		Message: message,
		Data:    data,
	})
}

func Fail(c *fiber.Ctx, code int, message string) error {
	return c.Status(code).JSON(Response{
		Status:  statusError,
		Message: message,
		// api-mobile.md error envelope: "data": [].
		Data: []any{},
	})
}

// ValidationError formats a validator error into a readable message.
func ValidationError(err error) string {
	var validationErrors validator.ValidationErrors
	if errors.As(err, &validationErrors) {
		for _, e := range validationErrors {
			return "Field '" + e.Field() + "' gagal validasi: " + e.Tag()
		}
	}
	return err.Error()
}
