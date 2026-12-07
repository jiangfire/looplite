# migrations

Every schema change that is not a plain incremental DDL is a SQL script in
this directory. The platform never runs these scripts itself: the operator
applies them with the database client of their choice, in numeric order, and
restarts the service afterwards.

## Two dialects

SQLite and MySQL do not share a dialect of DDL: a self-incrementing primary
key, a named index and a default on a text column are spelled differently,
and no spelling of them serves both. So the scripts live in two directories:

- `sqlite/` — the scripts for SQLite, the primary store of a single-node
  deployment (D3).
- `mysql/` — the scripts for MySQL 8.

Both directories hold the same schema: the same tables, the same columns in
the same order, the same primary keys, the same indexes and the same seed
rows. Only the spelling differs.

`looplite -migrate` applies the scripts of the dialect the database speaks:
the runner reads the name of the dialect from the connection and takes the
scripts from the matching directory. A script of one dialect never runs
against the other.

Three things differ between the two dialects and are worth knowing before
writing a script:

- MySQL 8 has no `CREATE INDEX IF NOT EXISTS` (error 1061) and SQLite cannot
  carry a *named* index inside `CREATE TABLE`. The MySQL scripts therefore
  declare their indexes inside the `CREATE TABLE` statement, the SQLite ones
  after it.
- MySQL has no transactional DDL: a script that fails halfway leaves the
  tables it created behind. Re-running it is safe (every statement is
  guarded), but the operator should look at the log.
- MySQL reads a backslash inside a string literal as an escape, SQLite reads
  it as a character. The MySQL seed scripts therefore double every backslash
  of a value; the rows they hold are the same rows.

The length of a column is a third thing that differs: SQLite has no length at
all, MySQL does. `dialect-notes.md` holds the lower bound of every column —
how wide it has to be, by the shape of the value it holds — and the parity
test holds the scripts and the row models to those bounds.

## Rules

- One script per change. Name it `NNN_description.sql`, with `NNN` increasing
  across the branch and across both directories. The number is the apply
  order.
- A script must be safe to run against the version that is deployed now, and
  it must say what it changes: a comment at the top states the version it
  applies to and what the operator has to do before or after running it.
- The service may run while a script is prepared, but it must be stopped
  while the script runs, unless the script says otherwise.
- `repo.Open()` only adds missing tables, columns and indexes with gorm's
  incremental DDL. It never rewrites data, never drops anything and never
  seeds rows.
- A change of the schema lands in both directories. The parity test
  (`migrations/parity_test.go`) compares the two script sets, the schema the
  service builds for itself and the rows of the seeds in every test run; the
  continuous integration compares the two running databases as well.

## Applying a script

```bash
sqlite3 /var/lib/looplite/looplite.db < migrations/sqlite/001_example.sql
```

For MySQL:

```bash
mysql -u looplite -p looplite < migrations/mysql/001_example.sql
```

The runner does the same in one step, and it writes down every script it
applied in the `schema_migrations` table:

```bash
looplite -migrate
```

## Freeze rule

A baseline script that has run against any real deployment counts as
published. From then on it is frozen: a later schema change is a new script,
never an edit of the executed one. Editing a baseline is only allowed while
no real environment has applied it (looplite pre-release, 2026-12: 001 was
edited in place for the schedule-rule columns of D19 under this rule, with
the supervisor's approval; it was edited once more the same day, to add the
index `idx_schedule_rules_due` the row models declare and the script had
left out — no real environment had applied 001 at that point, and the MySQL
twin of 001 was written the same way).

## Two upgrade paths, one schema

The service can reach a new schema two ways, and both land in the same
place. Restarting the binary runs `repo.Open`'s AutoMigrate, which creates
any missing table or column but never writes a `schema_migrations` row.
Running the binary with `-migrate` applies the scripts instead, recording
each one. When `-migrate` later meets a table AutoMigrate already built,
the `IF NOT EXISTS` forms and the duplicate-column tolerance make the
script a no-op that still gets recorded — so the ledger catches up with
reality and the two paths converge (observed on the A5/A-MENTIONS
upgrades: a database whose ledger stopped at 7 but whose tables reached
010 reported `applied [8 9 10 11]` and kept every legacy row).
