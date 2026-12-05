package repo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// jsonRow is the generic projection used to read JSON-payload tables.
type jsonRow struct {
	ID      string     `gorm:"column:id"`
	Name    string     `gorm:"column:name"`
	Payload []byte     `gorm:"column:payload"`
	Created *time.Time `gorm:"column:created_at"`
	Updated *time.Time `gorm:"column:updated_at"`
}

// payloadOne reads a single JSON payload row by primary key.
func payloadOne[T any](db *gorm.DB, table, id string) (T, bool) {
	var zero T
	var row jsonRow
	if err := db.Table(table).Where("id = ?", id).Take(&row).Error; err != nil {
		return zero, false
	}
	var item T
	if json.Unmarshal(row.Payload, &item) != nil {
		return zero, false
	}
	return item, true
}

// payloadList reads every JSON payload row matching the optional condition.
func payloadList[T any](db *gorm.DB, table, query string, args ...any) []T {
	q := db.Table(table)
	if query != "" {
		q = q.Where(query, args...)
	}
	var rows []jsonRow
	if err := q.Find(&rows).Error; err != nil {
		return []T{}
	}
	out := make([]T, 0, len(rows))
	for _, row := range rows {
		var item T
		if json.Unmarshal(row.Payload, &item) == nil {
			out = append(out, item)
		}
	}
	return out
}

// sortedNames returns the column names of a row in a stable order, so the
// generated SQL does not depend on the map iteration order.
func sortedNames(values map[string]any) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// upsert inserts a row, replacing every column when the primary key already
// exists. Callers pass the full desired row; CreatedAt preservation is the
// caller's responsibility (it copies the old value before writing).
func upsert(db *gorm.DB, table string, values map[string]any) error {
	cl := clause.OnConflict{DoUpdates: clause.AssignmentColumns(sortedNames(values))}
	if err := db.Table(table).Clauses(cl).Create(values).Error; err != nil {
		return fmt.Errorf("%s write: %w", table, err)
	}
	return nil
}

// upsertColumns inserts a row and updates only the given columns on conflict.
func upsertColumns(db *gorm.DB, table string, values map[string]any, updateCols []string) error {
	cl := clause.OnConflict{DoUpdates: clause.AssignmentColumns(updateCols)}
	if err := db.Table(table).Clauses(cl).Create(values).Error; err != nil {
		return fmt.Errorf("%s write: %w", table, err)
	}
	return nil
}

// insertIgnore inserts a row, keeping the existing row on conflict. gorm's
// OnConflict{DoNothing} renders an empty ON DUPLICATE KEY UPDATE clause on
// MySQL, so the dialect-specific statement is built here. Table and column
// names are compile-time literals; values are always bound as parameters.
func insertIgnore(db *gorm.DB, table string, values map[string]any) (bool, error) {
	names := sortedNames(values)
	cols := make([]string, len(names))
	placeholders := make([]string, len(names))
	args := make([]any, 0, len(names))
	for i, name := range names {
		cols[i] = "`" + name + "`"
		placeholders[i] = "?"
		args = append(args, values[name])
	}
	verb := "INSERT OR IGNORE"
	if db.Dialector.Name() == "mysql" {
		verb = "INSERT IGNORE"
	}
	stmt := fmt.Sprintf("%s INTO %s (%s) VALUES (%s)",
		verb, table, strings.Join(cols, ","), strings.Join(placeholders, ","))
	res := db.Exec(stmt, args...)
	return res.RowsAffected > 0, res.Error
}

// timePtr returns a nil pointer for the zero time, so an unset timestamp is
// stored as NULL instead of the year 1.
func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	value := t.UTC()
	return &value
}

// jsonBytes marshals a value for a JSON column.
func jsonBytes(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

// jsonUnmarshal unmarshals a JSON column into a value.
func jsonUnmarshal(raw []byte, v any) error {
	return json.Unmarshal(raw, v)
}
