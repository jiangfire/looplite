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
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"looplite/internal/repo"
)

// columnSpec is a column of a table: its name, the class of its type and the
// type as it is written down.
type columnSpec struct {
	name string
	// class is the kind of storage the type means. The two dialects spell the
	// same storage differently, so the comparison is by class.
	class string
	// declared is the type as the script writes it: "varchar(64)" on MySQL,
	// "text" on SQLite.
	declared string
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

	createTablePattern = regexp.MustCompile(`(?is)^create\s+table\s+(?:if\s+not\s+exists\s+)?` + tick + `(\w+)` + tick + `\s*\((.*)\)\s*(.*)$`)
	createIndexPattern = regexp.MustCompile(`(?is)^create\s+(unique\s+)?index\s+(?:if\s+not\s+exists\s+)?` + tick + `(\w+)` + tick + `\s+on\s+(?:` + tick + `)` + `(\w+)` + tick + `\s*\((.*)\)\s*$`)
	inlineKeyPattern   = regexp.MustCompile(`(?is)^(?:unique\s+)?key\s+` + tick + `(\w+)` + tick + `\s*\((.*)\)$`)
	primaryKeyPattern  = regexp.MustCompile(`(?is)^primary\s+key\s*\((.*)\)$`)
	columnPattern      = regexp.MustCompile("^`?(\\w+)`?\\s+(.*)$")
	alterAddPattern    = regexp.MustCompile(`(?is)^alter\s+table\s+` + tick + `(\w+)` + tick + `\s+add\s+(?:column\s+)?` + tick + `(\w+)` + tick + `\s+(.*)$`)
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
			case strings.HasPrefix(strings.ToLower(statement), "alter table"):
				table, column, err := parseAlterAddColumn(statement)
				if err != nil {
					t.Fatalf("%03d_%s: %v", script.Version, script.Name, err)
				}
				// An added column lands at the end of the table; the model
				// keeps the field in the same place.
				found := false
				for i := range spec.tables {
					if spec.tables[i].name != table {
						continue
					}
					spec.tables[i].columns = append(spec.tables[i].columns, column)
					found = true
				}
				if !found {
					t.Fatalf("%03d_%s: the alter names the unknown table %q", script.Version, script.Name, table)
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
		table.columns = append(table.columns, columnSpec{
			name: column[1], class: typeClass(declared), declared: declaredType(declared),
		})
	}
	return table, nil
}

// declaredType reads the type out of a column declaration: the type itself
// and, if it has one, its length or precision.
func declaredType(declaration string) string {
	fields := strings.Fields(declaration)
	if len(fields) == 0 {
		return ""
	}
	declared := strings.ToLower(fields[0])
	if len(fields) > 1 && strings.HasPrefix(fields[1], "(") {
		declared += fields[1]
	}
	return declared
}

// parseAlterAddColumn reads one ALTER TABLE that adds a column: the table it
// names and the column it adds.
func parseAlterAddColumn(statement string) (string, columnSpec, error) {
	match := alterAddPattern.FindStringSubmatch(statement)
	if match == nil {
		return "", columnSpec{}, fmt.Errorf("cannot read the added column of %q", firstLine(statement))
	}
	declared := match[3]
	return match[1], columnSpec{
		name: match[2], class: typeClass(declared), declared: declaredType(declared),
	}, nil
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

// The MySQL scripts have to obey the rules MySQL itself enforces, because
// MySQL refuses the statement otherwise:
//
//   - a table declares its engine and its character set: a table does not
//     inherit the character set of the connection;
//   - a text column never takes part in a key: MySQL refuses a key without a
//     key length on a text column (1170);
//   - an index name is unique in the whole schema: MySQL refuses a second
//     index of the same name (1061).
//
// The SQLite scripts have no such rules, so these checks run on the MySQL
// scripts alone.
func TestTheMySQLScriptsObeyTheRulesOfMySQL(t *testing.T) {
	list, err := Scripts(DialectMySQL)
	if err != nil {
		t.Fatal(err)
	}
	// The clause every table of the MySQL scripts carries.
	const tableOptions = "engine=innodb default charset=utf8mb4 collate=utf8mb4_unicode_ci"
	indexNames := map[string]string{}
	for _, script := range list {
		for _, statement := range splitStatements(script.SQL) {
			statement = strings.TrimSpace(statement)
			if !strings.HasPrefix(strings.ToLower(statement), "create table") {
				continue
			}
			table, err := parseCreateTable(statement)
			if err != nil {
				t.Fatalf("%03d_%s: %v", script.Version, script.Name, err)
			}
			if !strings.Contains(strings.ToLower(statement), tableOptions) {
				t.Errorf("%03d_%s: the table %q declares neither the engine nor the character set",
					script.Version, script.Name, table.name)
			}
			// A column that takes part in a key must be a bounded one.
			keyed := map[string]bool{}
			for _, column := range table.primary {
				keyed[column] = true
			}
			for _, index := range table.indexes {
				for _, column := range index.columns {
					keyed[column] = true
				}
			}
			for _, column := range table.columns {
				if !keyed[column.name] {
					continue
				}
				if isUnboundedType(column.declared) {
					t.Errorf("%03d_%s: the column %q takes part in a key but is declared %q; "+
						"MySQL refuses a text column in a key without a key length (1170)",
						script.Version, script.Name, column.name, column.declared)
				}
			}
			// An index name is unique in the whole schema.
			for _, index := range table.indexes {
				if other, taken := indexNames[index.name]; taken {
					t.Errorf("%03d_%s: the index %q is used by two tables (%s and %s); "+
						"MySQL refuses a duplicate index name (1061)",
						script.Version, script.Name, index.name, other, table.name)
				}
				indexNames[index.name] = table.name
			}
		}
	}
}

// isUnboundedType reports whether a type is one of the kinds MySQL refuses in
// a key: a text or a blob column needs a key length, and the scripts give
// none.
func isUnboundedType(declared string) bool {
	switch strings.ToLower(strings.TrimSpace(declared)) {
	case "text", "tinytext", "mediumtext", "longtext",
		"blob", "tinyblob", "mediumblob", "longblob", "json":
		return true
	}
	return false
}

// keyedColumns names the columns of a table that take part in its primary key
// or in one of its indexes.
func keyedColumns(table tableSpec) map[string]bool {
	keyed := map[string]bool{}
	for _, column := range table.primary {
		keyed[column] = true
	}
	for _, index := range table.indexes {
		for _, column := range index.columns {
			keyed[column] = true
		}
	}
	return keyed
}

// compareKeyedTextColumns checks the rule that binds the two dialects
// together: a column that is text on SQLite and takes part in a key must be a
// bounded varchar on MySQL, because MySQL refuses a text column in a key
// without a key length (1170). The length itself is the one the row model
// declares — the comparison of two running MySQL databases checks that.
func compareKeyedTextColumns(t *testing.T, label string, left, right schemaSpec) {
	t.Helper()
	for _, table := range left.tables {
		other, found := right.table(table.name)
		if !found {
			continue
		}
		keyed := keyedColumns(table)
		for _, column := range table.columns {
			if !keyed[column.name] || column.class != "text" {
				continue
			}
			mine := findColumn(other, column.name)
			if mine == nil {
				continue
			}
			if !strings.HasPrefix(mine.declared, "varchar(") {
				t.Errorf("%s: the column %q of the table %q is text on SQLite and takes part in a key, "+
					"but it is %q on MySQL; MySQL refuses a text column in a key (1170)",
					label, column.name, table.name, mine.declared)
			}
		}
	}
}

// findColumn reads one column of a table.
func findColumn(table tableSpec, name string) *columnSpec {
	for i := range table.columns {
		if table.columns[i].name == name {
			return &table.columns[i]
		}
	}
	return nil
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
	compareKeyedTextColumns(t, "dialects", parseScripts(t, sqliteScripts), parseScripts(t, mysqlScripts))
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

// The lower bounds of dialect-notes.md are the floor of every column: a
// column that holds a wider value must not be declared narrower, neither in
// the scripts nor in the row models.
//
// The bounds come from the shape of the values, not from the declaration of
// the models, so a model that somebody narrowed — by accident or on purpose
// — makes this test red instead of quietly truncating data on MySQL.
func TestTheColumnLengthsRespectTheirLowerBounds(t *testing.T) {
	bounds := lengthBounds(t)
	scripts, err := Scripts(DialectMySQL)
	if err != nil {
		t.Fatal(err)
	}
	schema := parseScripts(t, scripts)
	sizes := modelColumnSizes(t)
	for _, bound := range bounds {
		table, column := splitBoundName(bound.column)
		inScripts := false
		for _, spec := range schema.tables {
			if table != "" && spec.name != table {
				continue
			}
			for _, declared := range spec.columns {
				if declared.name != column {
					continue
				}
				inScripts = true
				capacity := capacityOf(declared.declared)
				if capacity > 0 && capacity < bound.width {
					t.Errorf("the script gives the column %q of the table %q %d characters, "+
						"the lower bound is %d", column, spec.name, capacity, bound.width)
				}
			}
		}
		if !inScripts {
			t.Errorf("the lower bound table names the column %q, but no script declares it",
				bound.column)
		}
		inModels := false
		for name, columns := range sizes {
			if table != "" && name != table {
				continue
			}
			size, found := columns[column]
			if !found {
				continue
			}
			inModels = true
			if size < bound.width {
				t.Errorf("the row model declares the column %q of the table %q %d characters, "+
					"the lower bound is %d", column, name, size, bound.width)
			}
		}
		if !inModels {
			t.Errorf("the lower bound table names the column %q, but no row model declares it",
				bound.column)
		}
	}
}

// The ids the platform mints are printed with a format string, and how long
// they are follows from that string: "wo-%013d-%04d" prints 27 characters
// today and 28 at the most.
//
// The lower bound table holds the format string and the length it prints
// today, so the numbers in the table are not a reading of the code — they
// are held against it. This test prints every one of those formats twice:
// with the arguments the code passes today, and with the arguments that
// print the longest id the format can ever print. A bound that is too
// small, a measurement that is out of date, a formula that no longer matches
// the code — each of them is red.
func TestTheMintedIDsRespectTheirLowerBounds(t *testing.T) {
	bounds := lengthBounds(t)
	byColumn := map[string]lengthBound{}
	for _, bound := range bounds {
		byColumn[bound.column] = bound
	}
	ids := mintedIDRecipes()
	printed := map[string]bool{}
	for _, id := range ids {
		printed[id.column] = true
		bound, found := byColumn[id.column]
		if !found {
			t.Errorf("the lower bound table has no row for the column %q", id.column)
			continue
		}
		if bound.format != id.format {
			t.Errorf("the lower bound table gives the column %q the format %q, "+
				"the id is minted with %q", id.column, bound.format, id.format)
			continue
		}
		today := len(fmt.Sprintf(id.format, id.today...))
		if bound.measured != today {
			t.Errorf("the column %q holds %d characters today, the lower bound table says %d",
				id.column, today, bound.measured)
		}
		if today > bound.width {
			t.Errorf("the column %q holds %d characters today, the lower bound is %d",
				id.column, today, bound.width)
		}
		widest := len(fmt.Sprintf(id.format, id.widest...))
		if widest > bound.width {
			t.Errorf("the column %q holds %d characters at the most, the lower bound is %d",
				id.column, widest, bound.width)
		}
		if floor := effectiveFloor(bounds, id.column); widest > floor {
			t.Errorf("the column %q holds %d characters at the most, but the columns that hold "+
				"it may be as narrow as %d", id.column, widest, floor)
		}
		for _, proof := range id.proof {
			if !strings.Contains(readSource(t, proof.file), proof.token) {
				t.Errorf("the file %q does not write %q any more: the id of the column %q has "+
					"changed shape, the lower bound table has to follow it",
					proof.file, proof.token, id.column)
			}
		}
	}
	// Every row that names a format is printed above. A row that nobody
	// prints is a row that nothing proves.
	for _, bound := range bounds {
		if bound.format == "" || printed[bound.column] {
			continue
		}
		t.Errorf("the lower bound table gives the column %q the format %q, but no test prints it",
			bound.column, bound.format)
	}
}

// mintedID is one id the platform mints itself.
type mintedID struct {
	// column is the column of the lower bound table the id lands in.
	column string
	// format is the format string the id is printed with.
	format string
	// today are the arguments the code passes today.
	today []any
	// widest are the arguments that print the longest id the format can
	// ever print.
	widest []any
	// proof is where the code writes the id down: the file and the way it
	// is written there. Every one of them has to be there, or the id has
	// changed shape and the table has to follow.
	proof []codeProof
}

// codeProof is one place where the code writes an id down.
type codeProof struct {
	file  string
	token string
}

// mintedIDRecipes are the ids the platform mints itself: the format the code
// prints them with, the arguments it passes today, and the arguments that
// print the longest id the format can ever print.
//
// The widest arguments are the ends of the types the code uses. A nanosecond
// timestamp is an int64: 19 digits today, and 20 with the sign of a negative
// number once the clock runs past the year 2262, when the nanosecond count
// of an int64 overflows. The counter of the collaboration ids is an int64 as
// well, and it has no cap: it prints 6 digits until the process has minted a
// million of them, 7 until a hundred million, and at most 20 — the sign of a
// negative number included — at the end of the range of an int64.
func mintedIDRecipes() []mintedID {
	now := time.Now().UTC().UnixNano()
	counter := int64(1)
	collabWidest := []any{int64(math.MinInt64), int64(math.MinInt64)}
	return []mintedID{
		{
			column: "work_orders.id",
			format: "wo-%013d-%04d",
			today:  []any{now, counter},
			widest: []any{int64(math.MinInt64), int64(9999)},
			proof:  []codeProof{{file: "repo/workorders.go", token: `"wo-%013d-%04d"`}},
		},
		{
			column: "api_tokens.id",
			format: "tok-%016x",
			today:  []any{uint64(0x0123456789abcdef)},
			widest: []any{uint64(math.MaxUint64)},
			proof: []codeProof{
				{file: "httpapi/auth_tokens.go", token: `"tok-" + hex.EncodeToString(sum[:8])`},
			},
		},
		{
			column: "work_order_comments.id",
			format: "comment-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/workorder_collab.go", token: `newCollabID("comment")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "work_order_events.id",
			format: "event-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/workorder_collab.go", token: `newCollabID("event")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "workflow_template_proposals.id",
			format: "proposal-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/flow_proposals.go", token: `newCollabID("proposal")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "schedule_rules.id",
			format: "rule-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/schedule_rules.go", token: `newCollabID("rule")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "issues.id",
			format: "issue-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/issues.go", token: `newCollabID("issue")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "issue_comments.id",
			format: "icomment-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/issues.go", token: `newCollabID("icomment")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "issue_events.id",
			format: "event-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/issues.go", token: `newCollabID("event")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "notifications.id",
			format: "notif-%013d-%06d",
			today:  []any{now, counter},
			widest: collabWidest,
			proof: []codeProof{
				{file: "repo/workorder_collab.go", token: `newCollabID("notif")`},
				{file: "repo/workorder_collab.go", token: `"%s-%013d-%06d"`},
			},
		},
		{
			column: "preview_sessions.id",
			format: "ps-%016x",
			today:  []any{uint64(0x0123456789abcdef)},
			widest: []any{uint64(math.MaxUint64)},
			proof: []codeProof{
				{file: "repo/previews.go", token: `"ps-" + hex.EncodeToString(raw)`},
				{file: "repo/previews.go", token: "make([]byte, 8)"},
			},
		},
	}
}

// effectiveFloor is how wide the column that holds a minted id has to be:
// every bound that speaks about that column counts, and the widest of them
// is the floor. The bound of the column itself counts, and so does a bound
// that names the column without a table — that one speaks about every column
// of that name.
func effectiveFloor(bounds []lengthBound, column string) int {
	table, name := splitBoundName(column)
	floor := 0
	for _, bound := range bounds {
		boundTable, boundName := splitBoundName(bound.column)
		if boundName != name {
			continue
		}
		if boundTable != "" && boundTable != table {
			continue
		}
		if bound.width > floor {
			floor = bound.width
		}
	}
	return floor
}

// readSource reads a file of the platform. The code that mints the ids is
// written down there, and the lower bound table has to agree with it.
func readSource(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "internal", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}

// lengthBound is one row of the lower bound table: the column it speaks
// about and how wide that column has to be.
type lengthBound struct {
	// column is the name of a column, or "table.column" for one column of
	// one table.
	column string
	// width is the lower bound, in characters.
	width int
	// measured is the length the value has today, in characters. It is zero
	// for a value the platform does not mint itself.
	measured int
	// format is the format string the value is minted with. It is empty for
	// a value the platform does not mint itself.
	format string
}

// lengthBounds reads the lower bound table out of dialect-notes.md. The table
// is the gate, so it is read from the file that holds it: there is one copy
// of the numbers, and the file is the thing a reader looks at.
func lengthBounds(t *testing.T) []lengthBound {
	t.Helper()
	raw, err := os.ReadFile("dialect-notes.md")
	if err != nil {
		t.Fatalf("read the lower bound table: %v", err)
	}
	bounds := []lengthBound{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) != 5 {
			continue
		}
		name := strings.TrimSpace(cells[0])
		if !strings.HasPrefix(name, "`") {
			// The head of the table and the rule under it.
			continue
		}
		column := strings.Trim(name, "`")
		width, err := strconv.Atoi(strings.TrimSpace(cells[1]))
		if err != nil {
			t.Fatalf("the lower bound of the column %q is %q, want a number",
				column, strings.TrimSpace(cells[1]))
		}
		bound := lengthBound{column: column, width: width}
		measured := strings.TrimSpace(cells[2])
		if measured != "—" {
			value, err := strconv.Atoi(measured)
			if err != nil {
				t.Fatalf("the measured length of the column %q is %q, want a number or a dash",
					column, measured)
			}
			bound.measured = value
		}
		formula := strings.TrimSpace(cells[3])
		if formula != "—" {
			bound.format = strings.Trim(formula, "`")
		}
		bounds = append(bounds, bound)
	}
	if len(bounds) < 10 {
		t.Fatalf("the lower bound table holds %d rows, want at least 10: the table is not readable",
			len(bounds))
	}
	return bounds
}

// splitBoundName splits "table.column" into its two parts. A bound that
// names a column only speaks about that column in every table.
func splitBoundName(bound string) (table, column string) {
	if dot := strings.Index(bound, "."); dot >= 0 {
		return bound[:dot], bound[dot+1:]
	}
	return "", bound
}

// capacityOf answers how many characters a declared type can hold. A type
// without a character capacity — an integer, a timestamp — holds no string
// and is answered with zero.
func capacityOf(declared string) int {
	declared = strings.ToLower(strings.TrimSpace(declared))
	switch {
	case strings.HasPrefix(declared, "varchar("):
		width, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(declared, "varchar("), ")"))
		if err != nil {
			return 0
		}
		return width
	case declared == "text":
		return 65535
	case declared == "mediumtext":
		return 16777215
	case declared == "longtext":
		return 4294967295
	}
	return 0
}

// modelColumnSizes reads the sizes the row models declare, table by table.
//
// The size is not visible in the database the service builds for itself — the
// SQLite driver writes every string as "text" — so the models are read where
// they are written down. Only the string columns count: a bound is about how
// many characters a value may hold.
func modelColumnSizes(t *testing.T) map[string]map[string]int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "internal", "repo", "models.go"))
	if err != nil {
		t.Fatalf("read the row models: %v", err)
	}
	source := string(raw)
	tables := map[string]string{}
	for _, match := range regexp.MustCompile(
		`func \((\w+)\) TableName\(\) string \{ return "(\w+)" \}`).FindAllStringSubmatch(source, -1) {
		tables[match[1]] = match[2]
	}
	field := regexp.MustCompile("^\\s*\\w+\\s+string\\s+`gorm:\"([^\"]*)\"`")
	column := regexp.MustCompile(`column:([a-z_]+)`)
	size := regexp.MustCompile(`size:(\d+)`)
	sizes := map[string]map[string]int{}
	for _, block := range regexp.MustCompile(`(?s)type (\w+) struct \{(.*?)\n\}`).FindAllStringSubmatch(source, -1) {
		table, found := tables[block[1]]
		if !found {
			continue
		}
		for _, line := range strings.Split(block[2], "\n") {
			match := field.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			name := column.FindStringSubmatch(match[1])
			width := size.FindStringSubmatch(match[1])
			if name == nil || width == nil {
				continue
			}
			if sizes[table] == nil {
				sizes[table] = map[string]int{}
			}
			value, err := strconv.Atoi(width[1])
			if err != nil {
				continue
			}
			sizes[table][name[1]] = value
		}
	}
	if len(sizes) < 10 {
		t.Fatalf("the row models hold %d tables with sized columns, want at least 10: "+
			"the models moved, point the reader at the file they live in now", len(sizes))
	}
	return sizes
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
		if sqliteRows.table != mysqlRows.table {
			t.Errorf("%03d_%s: the table differs: %q on SQLite and %q on MySQL",
				script.version, script.name, sqliteRows.table, mysqlRows.table)
		}
		if sqliteRows.rows != mysqlRows.rows {
			t.Errorf("%03d_%s: the rows differ", script.version, script.name)
		}
	}
}

// The MySQL seed absorbs a repeated row with an empty update. The columns it
// names have to be the columns of the primary key: an empty update of another
// column would write to it, and a re-run of the seed would change the row it
// meant to keep.
func TestTheMySQLSeedsAbsorbTheDuplicateOnTheKey(t *testing.T) {
	mysqlScripts, err := Scripts(DialectMySQL)
	if err != nil {
		t.Fatal(err)
	}
	schema := parseScripts(t, mysqlScripts)
	for _, script := range []struct {
		version int
		name    string
	}{{4, "seed_flow_templates"}, {6, "seed_resources"}} {
		rows, err := seedRows(t, DialectMySQL, script.version, script.name)
		if err != nil {
			t.Fatal(err)
		}
		table, found := schema.table(rows.table)
		if !found {
			t.Fatalf("%03d_%s: the table %q is not in the MySQL scripts",
				script.version, script.name, rows.table)
		}
		named := duplicateTargets(rows.duplicate)
		if strings.Join(named, ",") != strings.Join(table.primary, ",") {
			t.Errorf("%03d_%s: the empty update names %v, the primary key is %v",
				script.version, script.name, named, table.primary)
		}
	}
}

// duplicateTargets reads the columns of an ON DUPLICATE KEY UPDATE clause.
func duplicateTargets(clause string) []string {
	out := []string{}
	for _, part := range strings.Split(clause, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, _, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		out = append(out, strings.Trim(strings.TrimSpace(name), "`"))
	}
	return out
}

// seedRows holds the table, the column list and the row tuples of a seed
// script.
type seedRowsShape struct {
	table   string
	columns string
	rows    string
	// duplicate is the empty update the MySQL twin ends its statement
	// with.
	duplicate string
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
		duplicate := ""
		if i := strings.Index(strings.ToUpper(rows), " ON DUPLICATE KEY UPDATE "); i >= 0 {
			duplicate = strings.TrimSpace(rows[i+len(" ON DUPLICATE KEY UPDATE "):])
			rows = strings.TrimSpace(rows[:i])
		}
		if dialect == DialectMySQL {
			// MySQL reads \\ as one backslash; the SQLite script holds the
			// backslash itself.
			rows = strings.ReplaceAll(rows, `\\`, `\`)
		}
		return seedRowsShape{
			table: match[1], columns: match[2], rows: rows, duplicate: duplicate,
		}, nil
	}
	return seedRowsShape{}, fmt.Errorf("%03d_%s is missing in the %s scripts", version, name, dialect)
}
