// Package migrations holds the schema scripts of the platform and the runner
// that applies them.
//
// A script is plain SQL and stays the only place where a schema change is
// written down. The runner does one thing: it applies the scripts the
// database has not seen yet, in numeric order, and writes down every one it
// applied. It never writes rows of its own and it never runs on the start-up
// path of the service: the operator asks for it.
//
// The scripts come in two dialects, because SQLite and MySQL do not share a
// dialect of DDL: a self-incrementing primary key and a named index are
// spelled differently, and no statement spelling serves both. Each dialect
// has its own directory (sqlite/ and mysql/), the runner picks the one the
// database speaks, and a parity test keeps the two in step.
package migrations

import (
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

//go:embed sqlite/*.sql mysql/*.sql
var scripts embed.FS

// Dialects are the database dialects the platform ships scripts for. The name
// of a dialect is the name of its directory and the name gorm gives the
// dialect.
const (
	DialectSQLite = "sqlite"
	DialectMySQL  = "mysql"
)

// trackingTable holds the scripts that were applied already. It is the
// bookkeeping of the runner, not a part of the schema of the platform.
const trackingTable = "schema_migrations"

// Script is one schema script of this directory.
type Script struct {
	// Version is the number in the file name. It is the order of application.
	Version int
	// Name is the description in the file name.
	Name string
	// SQL is the script itself.
	SQL string
}

// Scripts returns the scripts of a dialect, ordered by version.
//
// The dialect names a directory of this package: the SQLite scripts and the
// MySQL scripts hold the same schema in the syntax of their database.
func Scripts(dialect string) ([]Script, error) {
	dialect = strings.TrimSpace(dialect)
	if dialect == "" {
		return nil, fmt.Errorf("migration dialect is required")
	}
	entries, err := fs.ReadDir(scripts, dialect)
	if err != nil {
		return nil, fmt.Errorf("migration dialect %q: %w", dialect, err)
	}
	list := make([]Script, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version, name, err := parseName(entry.Name())
		if err != nil {
			return nil, err
		}
		body, err := scripts.ReadFile(dialect + "/" + entry.Name())
		if err != nil {
			return nil, err
		}
		list = append(list, Script{Version: version, Name: name, SQL: string(body)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Version < list[j].Version })
	return list, nil
}

// parseName reads the name of a script: NNN_description.sql.
func parseName(file string) (int, string, error) {
	base := strings.TrimSuffix(file, ".sql")
	version, name, ok := strings.Cut(base, "_")
	if !ok {
		return 0, "", fmt.Errorf("migration %q must be named NNN_description.sql", file)
	}
	number, err := strconv.Atoi(version)
	if err != nil {
		return 0, "", fmt.Errorf("migration %q must start with a number: %w", file, err)
	}
	if number <= 0 {
		return 0, "", fmt.Errorf("migration %q must start with a number above zero", file)
	}
	return number, name, nil
}

// Apply applies the scripts the database has not seen yet and returns the
// versions it applied.
//
// The scripts it applies are the ones of the dialect the database speaks.
// Running it again applies nothing: the scripts are written so that they may
// run against a database that has them already, and every applied version is
// written down in the tracking table.
func Apply(db *gorm.DB) ([]int, error) {
	list, err := Scripts(db.Dialector.Name())
	if err != nil {
		return nil, err
	}
	if err := ensureTrackingTable(db); err != nil {
		return nil, err
	}
	applied, err := appliedVersions(db)
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(list))
	for _, script := range list {
		if applied[script.Version] {
			continue
		}
		if err := applyScript(db, script); err != nil {
			return out, err
		}
		out = append(out, script.Version)
	}
	return out, nil
}

// ensureTrackingTable creates the bookkeeping table of the runner.
func ensureTrackingTable(db *gorm.DB) error {
	statement := "CREATE TABLE IF NOT EXISTS `" + trackingTable + "` (" +
		"`version` integer PRIMARY KEY, `name` text, `applied_at` datetime)"
	return db.Exec(statement).Error
}

// appliedVersions reads the versions that were applied already.
func appliedVersions(db *gorm.DB) (map[int]bool, error) {
	applied := map[int]bool{}
	var rows []struct {
		Version int `gorm:"column:version"`
	}
	if err := db.Table(trackingTable).Find(&rows).Error; err != nil {
		return applied, err
	}
	for _, row := range rows {
		applied[row.Version] = true
	}
	return applied, nil
}

// addColumnPattern reads an ALTER TABLE statement that adds one column.
var addColumnPattern = regexp.MustCompile(`(?is)^alter\s+table\s+.+\s+add\s+(?:column\s+)`)

// applyScript runs one script and writes down that it ran.
func applyScript(db *gorm.DB, script Script) error {
	statements := splitStatements(script.SQL)
	if len(statements) == 0 {
		return fmt.Errorf("migration %03d_%s is empty", script.Version, script.Name)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				// An ADD COLUMN cannot be spelled idempotently in either
				// dialect (no IF NOT EXISTS). A column the database already
				// has is the shape the AutoMigrate of a service start leaves
				// behind, so the runner takes it as done instead of failing
				// the script.
				if addColumnPattern.MatchString(statement) &&
					strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
					continue
				}
				return fmt.Errorf("migration %03d_%s: %w", script.Version, script.Name, err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return db.Exec(
		"INSERT INTO `"+trackingTable+"` (`version`, `name`, `applied_at`) VALUES (?, ?, ?)",
		script.Version, script.Name, time.Now().UTC(),
	).Error
}

// splitStatements cuts a script into the statements it holds. A semicolon
// inside a string, a quoted name or a comment does not end a statement.
func splitStatements(body string) []string {
	var out []string
	var current strings.Builder
	var quote byte
	inLineComment := false
	inBlockComment := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case inLineComment:
			if ch == '\n' {
				inLineComment = false
				current.WriteByte(ch)
			}
			continue
		case inBlockComment:
			if ch == '*' && i+1 < len(body) && body[i+1] == '/' {
				inBlockComment = false
				i++
			}
			continue
		case quote != 0:
			current.WriteByte(ch)
			if ch == quote {
				// A doubled quote inside a string is an escaped quote.
				if i+1 < len(body) && body[i+1] == quote {
					current.WriteByte(body[i+1])
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch {
		case ch == '-' && i+1 < len(body) && body[i+1] == '-':
			inLineComment = true
			i++
		case ch == '/' && i+1 < len(body) && body[i+1] == '*':
			inBlockComment = true
			i++
		case ch == '\'' || ch == '"' || ch == '`':
			quote = ch
			current.WriteByte(ch)
		case ch == ';':
			if statement := strings.TrimSpace(current.String()); statement != "" {
				out = append(out, statement)
			}
			current.Reset()
		default:
			current.WriteByte(ch)
		}
	}
	if statement := strings.TrimSpace(current.String()); statement != "" {
		out = append(out, statement)
	}
	return out
}
