package migrations

// The schema of a running database, compared between the two dialects.
//
// The parity test above compares what the scripts say. This one compares what
// the databases really hold: two databases that were built by the same
// scripts, one on SQLite and one on MySQL, must hold the same tables, the
// same columns, the same kinds of values and the same indexes.
//
// The comparison runs on the databases the environment names, so it is the
// continuous integration that runs it: the MySQL scripts are executed for the
// first time there.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"looplite/internal/repo"
)

const (
	// EnvParitySQLiteDSN names the running SQLite database.
	EnvParitySQLiteDSN = "LOOPLITE_PARITY_SQLITE_DSN"
	// EnvParityMySQLDSN names the running MySQL database the scripts
	// installed.
	EnvParityMySQLDSN = "LOOPLITE_PARITY_MYSQL_DSN"
	// EnvParityMySQLRootDSN names the MySQL server without a database: the
	// comparison needs the right to create the database it builds in.
	EnvParityMySQLRootDSN = "LOOPLITE_PARITY_MYSQL_ROOT_DSN"
	// EnvParityAutoMigrateDB is the name of the database the service builds
	// for itself.
	EnvParityAutoMigrateDB = "LOOPLITE_PARITY_AUTOMIGRATE_DB"
)

// The two running databases must hold the same schema.
func TestTheLiveDatabasesHoldTheSameSchema(t *testing.T) {
	sqliteDSN := strings.TrimSpace(os.Getenv(EnvParitySQLiteDSN))
	mysqlDSN := strings.TrimSpace(os.Getenv(EnvParityMySQLDSN))
	if sqliteDSN == "" || mysqlDSN == "" {
		t.Skipf("%s and %s are not set: the comparison runs on running databases only",
			EnvParitySQLiteDSN, EnvParityMySQLDSN)
	}
	left := liveSchemaOfSQLite(t, sqliteDSN)
	right := liveSchemaOfMySQL(t, mysqlDSN)
	compareSchemas(t, "live databases", left, right)
}

// The schema the service builds for itself on MySQL must be the schema the
// scripts install: a deployment that starts on an empty database and a
// deployment that was migrated by hand end up with the same database.
//
// The database is created here, so the comparison needs the right of the
// server: the environment names the server and the name of the database.
func TestTheMySQLSchemaOfTheServiceMatchesTheScripts(t *testing.T) {
	scriptDSN := strings.TrimSpace(os.Getenv(EnvParityMySQLDSN))
	rootDSN := strings.TrimSpace(os.Getenv(EnvParityMySQLRootDSN))
	database := strings.TrimSpace(os.Getenv(EnvParityAutoMigrateDB))
	if scriptDSN == "" || rootDSN == "" || database == "" {
		t.Skipf("%s, %s and %s are not set: the comparison runs on running databases only",
			EnvParityMySQLDSN, EnvParityMySQLRootDSN, EnvParityAutoMigrateDB)
	}
	autoDSN := createMySQLDatabase(t, rootDSN, database)
	// The service builds the schema for itself: this is the path a
	// deployment that starts on an empty database takes.
	store, err := repo.Open(autoDSN)
	if err != nil {
		t.Fatalf("the service cannot build its schema on MySQL: %v", err)
	}
	defer store.Close()
	scripts := liveSchemaOfMySQL(t, scriptDSN)
	automigrated := liveSchemaOfMySQL(t, autoDSN)
	compareSchemas(t, "scripts and service", scripts, automigrated)
	// The types as they are written down: the length of a varchar column is
	// the one the row model declares, and the two must not drift apart.
	compareDeclaredTypes(t, "scripts and service", scripts, automigrated)
}

// The schema the service builds for itself on SQLite must be the schema the
// scripts install there too: a deployment that starts on an empty database
// and a deployment the operator migrated by hand end up with the same
// database.
//
// The comparison runs by the class of the storage and not by its spelling:
// SQLite has no length, so "text" and "longtext" are the same storage there.
func TestTheSQLiteSchemaOfTheServiceMatchesTheScripts(t *testing.T) {
	scriptDSN := strings.TrimSpace(os.Getenv(EnvParitySQLiteDSN))
	if scriptDSN == "" {
		t.Skipf("%s is not set: the comparison runs on a running database only",
			EnvParitySQLiteDSN)
	}
	// The service builds the schema for itself: this is the path a
	// deployment that starts on an empty database takes.
	store, err := repo.Open(filepath.Join(t.TempDir(), "automigrate.db"))
	if err != nil {
		t.Fatalf("the service cannot build its schema on SQLite: %v", err)
	}
	defer store.Close()
	compareSchemas(t, "scripts and service on sqlite",
		liveSchemaOfSQLite(t, scriptDSN), schemaOfSQLite(t, store))
}

// createMySQLDatabase creates the database on the server and answers the DSN
// that addresses it.
func createMySQLDatabase(t *testing.T, rootDSN, database string) string {
	t.Helper()
	store, err := repo.Connect(rootDSN)
	if err != nil {
		t.Fatalf("connect to the MySQL server: %v", err)
	}
	defer store.Close()
	statement := "CREATE DATABASE IF NOT EXISTS `" + database +
		"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	if err := store.DB.Exec(statement).Error; err != nil {
		t.Fatalf("create the database %s: %v", database, err)
	}
	slash := strings.LastIndex(rootDSN, "/")
	if slash < 0 {
		t.Fatalf("the DSN %q addresses no database", rootDSN)
	}
	return rootDSN[:slash+1] + database
}

// liveSchemaOfSQLite reads the schema of a running SQLite database.
func liveSchemaOfSQLite(t *testing.T, dsn string) schemaSpec {
	t.Helper()
	store, err := repo.Connect(dsn)
	if err != nil {
		t.Fatalf("connect to the SQLite database: %v", err)
	}
	defer store.Close()
	return schemaOfSQLite(t, store)
}

// liveSchemaOfMySQL reads the schema of a running MySQL database.
func liveSchemaOfMySQL(t *testing.T, dsn string) schemaSpec {
	t.Helper()
	store, err := repo.Connect(dsn)
	if err != nil {
		t.Fatalf("connect to the MySQL database: %v", err)
	}
	defer store.Close()

	var names []string
	if err := store.DB.Raw(
		"SELECT table_name FROM information_schema.tables " +
			"WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'",
	).Scan(&names).Error; err != nil {
		t.Fatalf("read the tables of the MySQL database: %v", err)
	}
	spec := schemaSpec{}
	for _, name := range names {
		if name == trackingTable {
			// The bookkeeping of the runner is not a part of the schema of
			// the platform.
			continue
		}
		table := tableSpec{name: name}
		var columns []struct {
			Name       string `gorm:"column:column_name"`
			DataType   string `gorm:"column:data_type"`
			ColumnType string `gorm:"column:column_type"`
		}
		if err := store.DB.Raw(
			"SELECT column_name, data_type, column_type FROM information_schema.columns "+
				"WHERE table_schema = DATABASE() AND table_name = ? ORDER BY ordinal_position",
			name,
		).Scan(&columns).Error; err != nil {
			t.Fatalf("read the columns of %s: %v", name, err)
		}
		for _, column := range columns {
			table.columns = append(table.columns, columnSpec{
				name: column.Name, class: mysqlTypeClass(column.DataType, column.ColumnType),
				declared: mysqlDeclaredType(column.ColumnType),
			})
		}
		var indexes []struct {
			Index     string `gorm:"column:index_name"`
			Column    string `gorm:"column:column_name"`
			NonUnique int    `gorm:"column:non_unique"`
		}
		if err := store.DB.Raw(
			"SELECT index_name, column_name, non_unique FROM information_schema.statistics "+
				"WHERE table_schema = DATABASE() AND table_name = ? ORDER BY index_name, seq_in_index",
			name,
		).Scan(&indexes).Error; err != nil {
			t.Fatalf("read the indexes of %s: %v", name, err)
		}
		for _, row := range indexes {
			if row.Index == "PRIMARY" {
				table.primary = append(table.primary, row.Column)
				continue
			}
			if len(table.indexes) == 0 || table.indexes[len(table.indexes)-1].name != row.Index {
				table.indexes = append(table.indexes, indexSpec{
					name: row.Index, unique: row.NonUnique == 0,
				})
			}
			table.indexes[len(table.indexes)-1].columns = append(
				table.indexes[len(table.indexes)-1].columns, row.Column)
		}
		spec.tables = append(spec.tables, table)
	}
	sort.Slice(spec.tables, func(i, j int) bool { return spec.tables[i].name < spec.tables[j].name })
	return spec
}

// mysqlTypeClass maps a type of a running MySQL database onto the class of
// storage it means. A boolean is a tinyint of one digit in MySQL; the rest
// is spelled like the scripts.
func mysqlTypeClass(dataType, columnType string) string {
	switch dataType {
	case "tinyint":
		if columnType == "tinyint(1)" {
			return "bool"
		}
		return "int"
	case "int", "integer", "smallint", "mediumint", "bigint":
		return "int"
	case "char", "varchar", "tinytext", "text", "mediumtext", "longtext":
		return "text"
	case "datetime", "timestamp":
		return "datetime"
	case "binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob":
		return "blob"
	case "bool", "boolean":
		return "bool"
	}
	return "other:" + dataType
}

// mysqlDeclaredType normalizes the spelling of a type so that two ways of
// writing the same type compare equal: a boolean is a tinyint of one digit,
// and the display width of an integer is not a part of the type.
func mysqlDeclaredType(declared string) string {
	declared = strings.ToLower(strings.TrimSpace(declared))
	switch declared {
	case "bool", "boolean":
		return "tinyint(1)"
	}
	for _, prefix := range []string{"bigint(", "int(", "smallint(", "mediumint("} {
		if strings.HasPrefix(declared, prefix) {
			return strings.SplitN(declared, "(", 2)[0]
		}
	}
	return declared
}

// compareDeclaredTypes compares the types as they are written down. The two
// dialects spell the same storage differently, so this comparison runs only
// between two MySQL databases: there it catches a length that the scripts and
// the row models disagree about.
func compareDeclaredTypes(t *testing.T, label string, left, right schemaSpec) {
	t.Helper()
	for _, table := range left.tables {
		other, found := right.table(table.name)
		if !found {
			continue
		}
		for i := range table.columns {
			if i >= len(other.columns) {
				break
			}
			if table.columns[i].name != other.columns[i].name {
				continue
			}
			if table.columns[i].declared != other.columns[i].declared {
				t.Errorf("%s: the column %q of the table %q is %q on the left and %q on the right",
					label, table.columns[i].name, table.name,
					table.columns[i].declared, other.columns[i].declared)
			}
		}
	}
}
