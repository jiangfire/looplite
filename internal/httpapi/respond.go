package httpapi

// The shared error answer of the HTTP transport. Every handler reports a
// failure the same way: the category decides the status code, the message is
// written for the operator and the extra fields travel along.

import (
	"net/http"

	"looplite/internal/apperr"

	"github.com/gin-gonic/gin"
)

// fail answers with a classified error, mapped onto the status code this
// transport uses for that category.
func fail(c *gin.Context, err *apperr.Error) {
	body := gin.H{}
	for key, value := range err.Fields {
		body[key] = value
	}
	body["error"] = err.Message
	c.JSON(statusFor(err.Kind), body)
}

// statusFor maps a failure category onto the HTTP status code.
func statusFor(kind apperr.Kind) int {
	switch kind {
	case apperr.Invalid:
		return http.StatusBadRequest
	case apperr.Unauthorized:
		return http.StatusUnauthorized
	case apperr.NotFound:
		return http.StatusNotFound
	case apperr.Conflict:
		return http.StatusConflict
	case apperr.Forbidden:
		return http.StatusForbidden
	case apperr.TooManyRequests:
		return http.StatusTooManyRequests
	case apperr.Unavailable:
		return http.StatusServiceUnavailable
	case apperr.Upstream:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
