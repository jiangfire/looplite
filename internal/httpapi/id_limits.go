package httpapi

// The ids a caller gives are bounded: the platform stores them in columns of
// a fixed width, and a value that does not fit is refused here, at the entry,
// before it reaches the store.
//
// Without this the two databases answer the same request differently.
// SQLite's text column takes any value, MySQL refuses the longer one — and
// it refuses it as a database error: a 500 that carries the vendor's text
// and the column's name, not the field the caller wrote. Refusing at the
// entry gives both databases the same answer, and gives the caller a name
// it can act on.
//
// The contract declares the same limits (docs/api/openapi.yaml). A test
// holds the two together.

import (
	"fmt"

	"looplite/internal/apperr"
	"looplite/internal/domain"

	"github.com/gin-gonic/gin"
)

// refuseTooLongID answers with "400" when a value is longer than the column
// it lands in. The message names the field the caller wrote and the limit it
// broke: the caller shortens the value, the platform never does it for the
// caller.
func refuseTooLongID(c *gin.Context, field, value string, limit int) bool {
	length := len([]rune(value))
	if length <= limit {
		return false
	}
	fail(c, apperr.Newf(apperr.Invalid, "%s is %d characters long, the limit is %d",
		field, length, limit).
		With("field", field).With("limit", limit).With("length", length))
	return true
}

// refuseTooLongAcceptance refuses the ids and the titles of the acceptance
// conditions a caller files. The value is measured as it is stored: the
// conditions are kept as they were written, spaces included.
func refuseTooLongAcceptance(c *gin.Context, items []domain.AcceptanceItem) bool {
	for i, item := range items {
		if refuseTooLongID(c, fmt.Sprintf("acceptance[%d].id", i), item.ID, domain.AcceptanceIDWidth) ||
			refuseTooLongID(c, fmt.Sprintf("acceptance[%d].title", i), item.Title, domain.TitleWidth) {
			return true
		}
	}
	return false
}

// refuseTooLongOutputs refuses the fields of the delivered artifacts a
// caller files. The values are measured as they are stored: the artifacts
// are kept as they were written, spaces included.
func refuseTooLongOutputs(c *gin.Context, outputs []domain.WorkOrderOutput) bool {
	for i, output := range outputs {
		if refuseTooLongID(c, fmt.Sprintf("outputs[%d].kind", i), output.Kind, domain.OutputKindWidth) ||
			refuseTooLongID(c, fmt.Sprintf("outputs[%d].title", i), output.Title, domain.TitleWidth) ||
			refuseTooLongID(c, fmt.Sprintf("outputs[%d].url", i), output.URL, domain.OutputURLWidth) {
			return true
		}
	}
	return false
}

// refuseTooLongResults refuses the ids of the acceptance results a caller
// files. The value is measured as it is stored: the results are kept as they
// were written, spaces included.
func refuseTooLongResults(c *gin.Context, results []domain.AcceptanceResult) bool {
	for i, result := range results {
		if refuseTooLongID(c, fmt.Sprintf("acceptanceResults[%d].acceptanceId", i),
			result.AcceptanceID, domain.AcceptanceIDWidth) {
			return true
		}
	}
	return false
}
