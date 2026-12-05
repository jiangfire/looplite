package domain

import "strings"

// CatalogOwned reports whether a catalog item belongs to the current project.
func CatalogOwned(itemProjectID, currentProjectID string) bool {
	item := strings.TrimSpace(itemProjectID)
	current := strings.TrimSpace(currentProjectID)
	return current != "" && item == current
}

// CatalogSharedWith reports whether a catalog item should appear in the
// "shared" tab of the current project. An item without a project id is
// platform-wide and stays visible to everybody.
func CatalogSharedWith(itemProjectID string, shared bool, currentProjectID string) bool {
	item := strings.TrimSpace(itemProjectID)
	current := strings.TrimSpace(currentProjectID)
	if item == "" {
		return true
	}
	if current != "" && item == current {
		return false
	}
	return shared
}

// CatalogVisible reports whether a project can see a catalog item: it owns it,
// the item was shared, or the item is a platform-wide record.
func CatalogVisible(itemProjectID string, shared bool, currentProjectID string) bool {
	return CatalogOwned(itemProjectID, currentProjectID) ||
		CatalogSharedWith(itemProjectID, shared, currentProjectID)
}

// KeepCatalogProjectID keeps an existing catalog item in its project when a
// write omits projectId (slim bootstrap PUT, old clients).
func KeepCatalogProjectID(incoming, existing string) string {
	if id := strings.TrimSpace(incoming); id != "" {
		return id
	}
	return strings.TrimSpace(existing)
}

// AssetVisible reports whether a resource belongs to the current project. An
// empty project id means a platform-wide default.
func AssetVisible(itemProjectID, currentProjectID string) bool {
	item := strings.TrimSpace(itemProjectID)
	current := strings.TrimSpace(currentProjectID)
	return item == "" || current == "" || item == current
}
