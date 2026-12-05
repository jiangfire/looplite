# migrations

Every schema change that is not a plain incremental DDL is a SQL script in
this directory. The platform never runs these scripts itself: the operator
applies them with the database client of their choice, in numeric order, and
restarts the service afterwards.

## Rules

- One script per change. Name it `NNN_description.sql`, with `NNN` increasing
  across the branch. The number is the apply order.
- A script must be safe to run against the version that is deployed now, and
  it must say what it changes: a comment at the top states the version it
  applies to and what the operator has to do before or after running it.
- The service may run while a script is prepared, but it must be stopped
  while the script runs, unless the script says otherwise.
- `repo.Open()` only adds missing tables, columns and indexes with gorm's
  incremental DDL. It never rewrites data, never drops anything and never
  seeds rows.

## Applying a script

```bash
sqlite3 /var/lib/looplite/looplite.db < migrations/001_example.sql
```

For MySQL:

```bash
mysql -u looplite -p looplite < migrations/001_example.sql
```

## Freeze rule

A baseline script that has run against any real deployment counts as
published. From then on it is frozen: a later schema change is a new script,
never an edit of the executed one. Editing a baseline is only allowed while
no real environment has applied it (looplite pre-release, 2026-12: 001 was
edited in place for the schedule-rule columns of D19 under this rule, with
the supervisor's approval).
