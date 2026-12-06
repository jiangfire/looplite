package httpapi

// The shared error answer of the HTTP transport. Every handler reports a
// failure the same way: the category decides the status code, the message is
// written for the operator and the extra fields travel along.

import (
	"errors"
	"net/http"

	"looplite/internal/apperr"
	"looplite/internal/repo"
	"looplite/internal/workflow"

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

// failErr answers with an error from the domain or the store, mapped onto the
// category this transport uses for it: a version conflict is a 409 the caller
// retries, an illegal move or an invalid template is a 400 the caller fixes.
func failErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repo.ErrWorkOrderConflict), errors.Is(err, repo.ErrProposalConflict), errors.Is(err, repo.ErrFrequencyLimit), errors.Is(err, repo.ErrIssueConflict):
		fail(c, apperr.New(apperr.Conflict, err.Error()))
	case errors.Is(err, repo.ErrProposalNotFound):
		fail(c, apperr.New(apperr.NotFound, err.Error()))
	case errors.Is(err, workflow.ErrIllegalMove), errors.Is(err, workflow.ErrInvalidTemplate):
		fail(c, apperr.New(apperr.Invalid, err.Error()))
	default:
		if classified, ok := apperr.As(err); ok {
			fail(c, classified)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
