// Package repo is the gorm-backed persistence layer of LoopLite. SQLite is the
// primary datastore of a single-node deployment; MySQL stays available for
// deployments that need it. There is no second in-memory implementation.
package repo

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"looplite/internal/credcrypt"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// deps is the dependency every domain repo shares. The only shared dependency
// of the repo layer is the gorm handle.
type deps struct {
	DB *gorm.DB
}

func (d *deps) isMySQL() bool {
	return d.DB != nil && d.DB.Dialector.Name() == "mysql"
}

// sqlJSONText returns a portable "extract text at JSON path" expression.
// MySQL needs the JSON_UNQUOTE wrapper; sqlite's json_extract already returns
// unquoted text for string values.
func (d *deps) sqlJSONText(path string) string {
	if d.isMySQL() {
		return "JSON_UNQUOTE(JSON_EXTRACT(payload, ?))"
	}
	return "json_extract(payload, ?)"
}

// sqlPayloadJSONText is the literal-path variant of sqlJSONText for SELECT
// projections that cannot bind the path as a parameter. path is the JSON path
// below "$." and must be a code constant, never user input.
func (d *deps) sqlPayloadJSONText(path string) string {
	if d.isMySQL() {
		return "JSON_UNQUOTE(JSON_EXTRACT(payload, '$." + path + "'))"
	}
	return "json_extract(payload, '$." + path + "')"
}

// locking returns the query with a row-lock clause on MySQL. sqlite serializes
// writers already, so no clause is needed there.
func (d *deps) locking(q *gorm.DB) *gorm.DB {
	if d.isMySQL() {
		return q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return q
}

// UsersRepo owns the accounts and the platform-wide roles.
type UsersRepo struct {
	*deps
	// keyring seals stored credentials; installed by SetCredentialKeyring.
	keyringMu sync.RWMutex
	keyring   *credcrypt.Keyring
}

// TokensRepo owns the API tokens.
type TokensRepo struct {
	*deps
	users *UsersRepo
}

// PreviewsRepo owns the previews a work order delivers, the sessions that
// grant access to them and the bundles that hold their content.
type PreviewsRepo struct {
	*deps
}

// Store 组合各领域 Repo。领域 Repo 以匿名指针嵌入（未导出类型）：包外仅能
// 通过提升的方法调用，与现有调用形态完全兼容（方法提升对未导出类型同样生效）。
type Store struct {
	*deps
	*UsersRepo
	*TokensRepo
	*NotificationsRepo
	*WorkOrdersRepo
	*ScheduleRulesRepo
	*FlowTemplatesRepo
	*ResourcesRepo
	*ProjectsRepo
	*IssuesRepo
	*PreviewsRepo
}

// newStore wires the shared deps and every cross-domain pointer. Domains have
// no cycles, so a single construction pass is enough.
func newStore(db *gorm.DB) *Store {
	d := &deps{DB: db}
	s := &Store{deps: d}
	s.UsersRepo = &UsersRepo{deps: d}
	s.TokensRepo = &TokensRepo{deps: d, users: s.UsersRepo}
	s.NotificationsRepo = &NotificationsRepo{deps: d}
	s.WorkOrdersRepo = &WorkOrdersRepo{deps: d, users: s.UsersRepo, notifications: s.NotificationsRepo}
	s.FlowTemplatesRepo = &FlowTemplatesRepo{deps: d, orders: s.WorkOrdersRepo}
	s.ProjectsRepo = &ProjectsRepo{deps: d}
	s.IssuesRepo = &IssuesRepo{deps: d, projects: s.ProjectsRepo}
	s.ScheduleRulesRepo = &ScheduleRulesRepo{deps: d, flows: s.FlowTemplatesRepo, orders: s.WorkOrdersRepo, projects: s.ProjectsRepo}
	s.ResourcesRepo = &ResourcesRepo{deps: d}
	s.PreviewsRepo = &PreviewsRepo{deps: d}
	return s
}

// Open connects the store to the configured datastore and completes the
// incremental DDL the database is missing. The DSN decides the driver: a
// MySQL DSN (user:pass@tcp(host)/db) opens MySQL, anything else is a SQLite
// file path. An empty DSN is a configuration error, not a reason to invent
// state somewhere else.
//
// The schema baseline, the data migrations and the seed rows are NOT run from
// code: they are plain SQL scripts under migrations/, applied by the
// operator. What runs here only adds the tables, columns and indexes that
// are missing.
func Open(dsn string) (*Store, error) {
	s, err := Connect(dsn)
	if err != nil {
		return nil, err
	}
	if err := autoMigrateIncremental(s.DB); err != nil {
		s.Close()
		return nil, fmt.Errorf("auto migrate: %w", err)
	}
	return s, nil
}

// Connect opens the store without touching the schema. It is what the
// migration runner uses: the scripts under migrations/ are the authority for
// the schema, and they must see the database as the operator left it.
func Connect(dsn string) (*Store, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("LOOPLITE_DB_DSN"))
	}
	if dsn == "" {
		return nil, errors.New("LOOPLITE_DB_DSN 未配置：缺少数据源 DSN 时拒绝启动")
	}
	db, err := openDB(dsn)
	if err != nil {
		return nil, err
	}
	return newStore(db), nil
}

// openDB opens the gorm handle for the DSN.
func openDB(dsn string) (*gorm.DB, error) {
	config := &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)}
	if isMySQLDSN(dsn) {
		if !strings.Contains(dsn, "charset=") {
			if strings.Contains(dsn, "?") {
				dsn += "&charset=utf8mb4&collation=utf8mb4_unicode_ci"
			} else {
				dsn += "?charset=utf8mb4&collation=utf8mb4_unicode_ci"
			}
		}
		if !strings.Contains(dsn, "parseTime=") {
			dsn += "&parseTime=true&loc=UTC"
		}
		db, err := gorm.Open(mysql.Open(dsn), config)
		if err != nil {
			return nil, fmt.Errorf("mysql open: %w", err)
		}
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.SetMaxOpenConns(32)
			sqlDB.SetMaxIdleConns(8)
			sqlDB.SetConnMaxLifetime(30 * time.Minute)
			if err := sqlDB.Ping(); err != nil {
				return nil, fmt.Errorf("mysql ping: %w", err)
			}
		}
		return db, nil
	}
	db, err := gorm.Open(sqlite.Open(dsn), config)
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		// SQLite serializes writers; one connection keeps the locking simple.
		sqlDB.SetMaxOpenConns(1)
	}
	return db, nil
}

// isMySQLDSN reports whether the DSN addresses a MySQL server.
func isMySQLDSN(dsn string) bool {
	return strings.Contains(dsn, "@tcp(") || strings.HasPrefix(dsn, "mysql://")
}

// IsMySQLDSN reports whether the DSN addresses a MySQL server. The rule lives
// here, so that every part of the platform reads a datastore the same way.
func IsMySQLDSN(dsn string) bool { return isMySQLDSN(dsn) }

// Close releases the underlying connection pool. The gorm handle is kept so
// in-flight background goroutines fail gracefully ("sql: database is closed")
// instead of panicking on a nil handle.
func (s *Store) Close() {
	if s.DB == nil {
		return
	}
	if sqlDB, err := s.DB.DB(); err == nil {
		_ = sqlDB.Close()
	}
}
