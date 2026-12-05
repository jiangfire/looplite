package repo

// Paging limits shared by every list endpoint. A caller may ask for fewer
// rows; the upper bound keeps one request from reading the whole table.
const (
	defaultPageLimit = 50
	maxPageLimit     = 500
)

// clampPageLimit returns the effective page size of a request.
func clampPageLimit(limit int) int {
	if limit <= 0 {
		return defaultPageLimit
	}
	if limit > maxPageLimit {
		return maxPageLimit
	}
	return limit
}

// pageOffset returns the offset of a page.
func pageOffset(page, limit int) int {
	if page <= 1 {
		return 0
	}
	return (page - 1) * clampPageLimit(limit)
}
