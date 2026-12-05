package migrations

// The schema of the platform is written down twice: once in the SQLite
// scripts and once in the MySQL scripts. Two copies drift, and a drift that
// nobody notices shows up in production as a table that is missing a column
// on one database only.
//
// So the drift is caught here, by machine, in every test run:
//
//  1. the two script sets describe the same schema (same tables, same
//     columns in the same order, same primary keys, same indexes; types are
//     compared by class, because the dialects spell them differently);
//  2. the scripts describe the schema the service builds for itself (the
//     tables gorm's incremental DDL creates from the row models);
//  3. the seed scripts hold the same rows (the payload of a seed is data:
//     the two databases must hold the same data).

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"looplite/internal/repo"
)

// columnSpec is a column of a table: its name and the class of its type.
type columnSpec struct {
	name  string
	class string
}

// indexSpec is an index of a table: its name, the columns it covers and
// whether it is unique.
type indexSpec struct {
	name    string
	columns []string
	unique  bool
}

// tableSpec is a table: its columns in declaration order, its primary key
// and its indexes.
type tableSpec struct {
	name    string
	columns []columnSpec
	primary []string
	indexes []indexSpec
}

// schemaSpec is a whole schema: its tables, ordered by name.
type schemaSpec struct {
	tables []tableSpec
}

func (s schemaSpec) table(name string) (tableSpec, bool) {
	for _, table := range s.tables {
		if table.name == name {
			return table, true
		}
	}
	return tableSpec{}, false
}

// typeClass maps a declared type onto the class of storage it means. The two
// dialects spell the same storage differently, so the comparison is by class:
//
//	SQLite                    MySQL
//	integer                   bigint
//	text                      varchar(n) / longtext
//	numeric (boolean)         boolean
//	datetime                  datetime(3)
//	blob                      longblob
func typeClass(declared string) string {
	declared = strings.ToLower(strings.TrimSpace(declared))
	switch {
	case declared == "numeric" || strings.Contains(declared, "bool"):
		return "bool"
	case strings.Contains(declared, "int"):
		return "int"
	case strings.Contains(declared, "datetime") || strings.Contains(declared, "timestamp"):
		return "datetime"
	case strings.Contains(declared, "blob"):
		return "blob"
	case strings.Contains(declared, "text") || strings.Contains(declared, "char"):
		return "text"
	default:
		return "other:" + declared
	}
}

var (
	// tick is the optional backtick around an identifier.
	tick = "`?"

	createTablePattern = regexp.MustCompile(`(?is)^create\s+table\s+(?:if\s+not\s+exists\s+)?` + tick + `(\w+)` + tick + `\s*\((.*)\)\s*$`)
	createIndexPattern = regexp.MustCompile(`(?is)^create\s+(unique\s+)?index\s+(?:if\s+not\s+exists\s+)?` + tick + `(\w+)` + tick + `\s+on\s+(?:` + tick + `)` + `(\w+)` + tick + `\s*\((.*)\)\s*$`)
	inlineKeyPattern   = regexp.MustCompile(`(?is)^(?:unique\s+)?key\s+` + tick + `(\w+)` + tick + `\s*\((.*)\)$`)
	primaryKeyPattern  = regexp.MustCompile(`(?is)^primary\s+key\s*\((.*)\)$`)
	columnPattern      = regexp.MustCompile("^`?(\\w+)`?\\s+(.*)$")
)

// parseScripts reads the schema the scripts of a dialect declare.
func parseScripts(t *testing.T, list []Script) schemaSpec {
	t.Helper()
	spec := schemaSpec{}
	for _, script := range list {
		for _, statement := range splitStatements(script.SQL) {
			statement = strings.TrimSpace(statement)
			if statement == "" {
				continue
			}
			switch {
			case strings.HasPrefix(strings.ToLower(statement), "create table"):
				table, err := parseCreateTable(statement)
				if err != nil {
					t.Fatalf("%03d_%s: %v", script.Version, script.Name, err)
				}
				spec.tables = append(spec.tables, table)
			case strings.HasPrefix(strings.ToLower(statement), "create index"),
				strings.HasPrefix(strings.ToLower(statement), "create unique index"):
				name, columns, unique, err := parseCreateIndex(statement)
				if err != nil {
					t.Fatalf("%03d_%s: %v", script.Version, script.Name, err)
				}
				for i := range spec.tables {
					if spec.tables[i].name != tableOfIndex(statement) {
						continue
					}
					spec.tables[i].indexes = append(spec.tables[i].indexes,
						indexSpec{name: name, columns: columns, unique: unique})
				}
			}
		}
	}
	sort.Slice(spec.tables, func(i, j int) bool { return spec.tables[i].name < spec.tables[j].name })
	return spec
}

// parseCreateTable reads one CREATE TABLE statement.
func parseCreateTable(statement string) (tableSpec, error) {
	match := createTablePattern.FindStringSubmatch(statement)
	if match == nil {
		return tableSpec{}, fmt.Errorf("cannot read the table of %q", firstLine(statement))
	}
	table := tableSpec{name: match[1]}
	for _, item := range splitTopLevel(match[2]) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if key := primaryKeyPattern.FindStringSubmatch(item); key != nil {
			table.primary = append(table.primary, columnNames(key[1])...)
			continue
		}
		if key := inlineKeyPattern.FindStringSubmatch(item); key != nil {
			table.indexes = append(table.indexes, indexSpec{
				name:    key[1],
				columns: columnNames(key[2]),
				unique:  strings.HasPrefix(strings.ToLower(item), "unique"),
			})
			continue
		}
		column := columnPattern.FindStringSubmatch(item)
		if column == nil {
			return tableSpec{}, fmt.Errorf("cannot read the column %q of table %q", item, table.name)
		}
		declared := column[2]
		if strings.Contains(strings.ToLower(declared), "primary key") {
			table.primary = append(table.primary, column[1])
		}
		table.columns = append(table.columns, columnSpec{name: column[1], class: typeClass(declared)})
	}
	return table, nil
}

// parseCreateIndex reads one CREATE INDEX statement.
func parseCreateIndex(statement string) (string, []string, bool, error) {
	match := createIndexPattern.FindStringSubmatch(statement)
	if match == nil {
		return "", nil, false, fmt.Errorf("cannot read the index of %q", firstLine(statement))
	}
	return match[2], columnNames(match[4]), strings.TrimSpace(match[1]) != "", nil
}

// tableOfIndex returns the table an index statement belongs to.
func tableOfIndex(statement string) string {
	match := createIndexPattern.FindStringSubmatch(statement)
	if match == nil {
		return ""
	}
	return match[3]
}

// columnNames reads a list of column names.
func columnNames(raw string) []string {
	out := []string{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		part = strings.Trim(part, "`")
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// An index may cover an expression; only plain names are compared.
		if name := columnPattern.FindStringSubmatch(part); name != nil {
			out = append(out, name[1])
			continue
		}
		out = append(out, part)
	}
	return out
}

// splitTopLevel cuts a comma separated list at the commas that are not
// inside parentheses or quotes.
func splitTopLevel(body string) []string {
	out := []string{}
	depth, quote := 0, byte(0)
	start := 0
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"' || ch == '`':
			quote = ch
		case ch == '(':
			depth++
		case ch == ')':
			depth--
		case ch == ',' && depth == 0:
			out = append(out, body[start:i])
			start = i + 1
		}
	}
	out = append(out, body[start:])
	return out
}

// firstLine shortens a statement for an error message.
func firstLine(statement string) string {
	if i := strings.IndexByte(statement, '\n'); i >= 0 {
		return statement[:i]
	}
	return statement
}

// compareSchemas reports the differences between two schemas.
func compareSchemas(t *testing.T, label string, left, right schemaSpec) {
	t.Helper()
	leftNames := map[string]bool{}
	for _, table := range left.tables {
		leftNames[table.name] = true
	}
	rightNames := map[string]bool{}
	for _, table := range right.tables {
		rightNames[table.name] = true
	}
	for _, table := range left.tables {
		if !rightNames[table.name] {
			t.Errorf("%s: table %q is missing on the right", label, table.name)
		}
	}
	for _, table := range right.tables {
		if !leftNames[table.name] {
			t.Errorf("%s: table %q is missing on the left", label, table.name)
		}
	}
	for _, leftTable := range left.tables {
		rightTable, found := right.table(leftTable.name)
		if !found {
			continue
		}
		if len(leftTable.columns) != len(rightTable.columns) {
			t.Errorf("%s: table %q has %d columns on the left and %d on the right",
				label, leftTable.name, len(leftTable.columns), len(rightTable.columns))
		}
		for i := range leftTable.columns {
			if i >= len(rightTable.columns) {
				break
			}
			if leftTable.columns[i].name != rightTable.columns[i].name {
				t.Errorf("%s: table %q column %d is %q on the left and %q on the right",
					label, leftTable.name, i, leftTable.columns[i].name, rightTable.columns[i].name)
				continue
			}
			if leftTable.columns[i].class != rightTable.columns[i].class {
				t.Errorf("%s: table %q column %q is of class %q on the left and %q on the right",
					label, leftTable.name, leftTable.columns[i].name,
					leftTable.columns[i].class, rightTable.columns[i].class)
			}
		}
		if strings.Join(leftTable.primary, ",") != strings.Join(rightTable.primary, ",") {
			t.Errorf("%s: table %q has the primary key (%s) on the left and (%s) on the right",
				label, leftTable.name, strings.Join(leftTable.primary, ","),
				strings.Join(rightTable.primary, ","))
		}
		leftIndexes := map[string]string{}
		for _, index := range leftTable.indexes {
			leftIndexes[index.name] = fmt.Sprintf("%s|%t", strings.Join(index.columns, ","), index.unique)
		}
		rightIndexes := map[string]string{}
		for _, index := range rightTable.indexes {
			rightIndexes[index.name] = fmt.Sprintf("%s|%t", strings.Join(index.columns, ","), index.unique)
		}
		for name, spec := range leftIndexes {
			other, found := rightIndexes[name]
			if !found {
				t.Errorf("%s: table %q has no index %q on the right", label, leftTable.name, name)
				continue
			}
			if spec != other {
				t.Errorf("%s: table %q index %q is %q on the left and %q on the right",
					label, leftTable.name, name, spec, other)
			}
		}
		for name := range rightIndexes {
			if _, found := leftIndexes[name]; !found {
				t.Errorf("%s: table %q has no index %q on the left", label, leftTable.name, name)
			}
		}
	}
}

// The two dialects must declare the same schema.
func TestTheTwoDialectsDeclareTheSameSchema(t *testing.T) {
	sqliteScripts, err := Scripts(DialectSQLite)
	if err != nil {
		t.Fatal(err)
	}
	mysqlScripts, err := Scripts(DialectMySQL)
	if err != nil {
		t.Fatal(err)
	}
	if len(sqliteScripts) != len(mysqlScripts) {
		t.Fatalf("%d SQLite scripts and %d MySQL scripts", len(sqliteScripts), len(mysqlScripts))
	}
	for i := range sqliteScripts {
		if sqliteScripts[i].Version != mysqlScripts[i].Version || sqliteScripts[i].Name != mysqlScripts[i].Name {
			t.Fatalf("script %d is %03d_%s on SQLite and %03d_%s on MySQL",
				i, sqliteScripts[i].Version, sqliteScripts[i].Name,
				mysqlScripts[i].Version, mysqlScripts[i].Name)
		}
	}
	compareSchemas(t, "dialects", parseScripts(t, sqliteScripts), parseScripts(t, mysqlScripts))
}

// The scripts must describe the schema the service builds for itself: the
// tables gorm's incremental DDL creates from the row models. A column that
// the models know and the scripts do not is a column that exists in one
// database only.
func TestTheScriptsDescribeTheSchemaOfTheService(t *testing.T) {
	sqliteScripts, err := Scripts(DialectSQLite)
	if err != nil {
		t.Fatal(err)
	}
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	model := schemaOfSQLite(t, store)
	compareSchemas(t, "scripts and models", parseScripts(t, sqliteScripts), model)
}

// schemaOfSQLite reads the schema of a database that the service built for
// itself.
func schemaOfSQLite(t *testing.T, store *repo.Store) schemaSpec {
	t.Helper()
	var rows []struct {
		Name string
		SQL  string
	}
	if err := store.DB.Raw(
		"SELECT name, sql FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'",
	).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	spec := schemaSpec{}
	for _, row := range rows {
		if row.Name == trackingTable {
			// The bookkeeping of the runner is not a part of the schema of
			// the platform.
			continue
		}
		table, err := parseCreateTable(row.SQL)
		if err != nil {
			t.Fatalf("the service created an unreadable table %q: %v", row.Name, err)
		}
		spec.tables = append(spec.tables, table)
	}
	var indexes []struct {
		Name string
		SQL  string
	}
	if err := store.DB.Raw(
		"SELECT name, sql FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL",
	).Scan(&indexes).Error; err != nil {
		t.Fatal(err)
	}
	for _, index := range indexes {
		name, columns, unique, err := parseCreateIndex(index.SQL)
		if err != nil {
			t.Fatalf("the service created an unreadable index %q: %v", index.Name, err)
		}
		for i := range spec.tables {
			if spec.tables[i].name != tableOfIndex(index.SQL) {
				continue
			}
			spec.tables[i].indexes = append(spec.tables[i].indexes,
				indexSpec{name: name, columns: columns, unique: unique})
		}
	}
	sort.Slice(spec.tables, func(i, j int) bool { return spec.tables[i].name < spec.tables[j].name })
	return spec
}

// The seed rows are data: the two databases must hold the same data. The
// rows of a seed may differ in one way only — MySQL reads a backslash inside
// a string literal as an escape, SQLite reads it as a character, so the
// MySQL twin doubles it.
func TestTheSeedScriptsHoldTheSameRows(t *testing.T) {
	for _, script := range []struct {
		version int
		name    string
	}{{4, "seed_flow_templates"}, {6, "seed_resources"}} {
		sqliteRows, err := seedRows(t, DialectSQLite, script.version, script.name)
		if err != nil {
			t.Fatal(err)
		}
		mysqlRows, err := seedRows(t, DialectMySQL, script.version, script.name)
		if err != nil {
			t.Fatal(err)
		}
		if sqliteRows.columns != mysqlRows.columns {
			t.Errorf("%03d_%s: the columns differ:\n  sqlite: %s\n  mysql:  %s",
				script.version, script.name, sqliteRows.columns, mysqlRows.columns)
		}
		if sqliteRows.rows != mysqlRows.rows {
			t.Errorf("%03d_%s: the rows differ", script.version, script.name)
		}
	}
}

// seedRows holds the column list and the row tuples of a seed script.
type seedRowsShape struct {
	columns string
	rows    string
}

var seedHeadPattern = regexp.MustCompile(`(?is)^insert\s+(?:or\s+ignore\s+)?into\s+` + "`?" + `(\w+)` + "`?" + `\s*\((.*?)\)\s*values\s*`)

// seedRows reads the rows of one seed script of a dialect.
func seedRows(t *testing.T, dialect string, version int, name string) (seedRowsShape, error) {
	t.Helper()
	list, err := Scripts(dialect)
	if err != nil {
		return seedRowsShape{}, err
	}
	for _, script := range list {
		if script.Version != version || script.Name != name {
			continue
		}
		body := strings.TrimSpace(script.SQL)
		var statement string
		for _, candidate := range splitStatements(body) {
			candidate = strings.TrimSpace(candidate)
			if strings.HasPrefix(strings.ToLower(candidate), "insert") {
				statement = candidate
				break
			}
		}
		if statement == "" {
			return seedRowsShape{}, fmt.Errorf("%03d_%s has no INSERT statement", version, name)
		}
		match := seedHeadPattern.FindStringSubmatch(statement)
		if match == nil {
			return seedRowsShape{}, fmt.Errorf("%03d_%s: cannot read the INSERT statement", version, name)
		}
		rows := strings.TrimSpace(statement[len(match[0]):])
		// The MySQL twin ends the statement with the no-op assignment that
		// keeps a re-run of the seed harmless.
		if i := strings.Index(strings.ToUpper(rows), " ON DUPLICATE KEY UPDATE "); i >= 0 {
			rows = strings.TrimSpace(rows[:i])
		}
		if dialect == DialectMySQL {
			// MySQL reads \\ as one backslash; the SQLite script holds the
			// backslash itself.
			rows = strings.ReplaceAll(rows, `\\`, `\`)
		}
		return seedRowsShape{columns: match[2], rows: rows}, nil
	}
	return seedRowsShape{}, fmt.Errorf("%03d_%s is missing in the %s scripts", version, name, dialect)
}
