--
-- Projects (运营面重建, A5).
--
-- One row per project: the delivery unit a work order belongs to. The id is
-- chosen by the platform admin who opens the project and never changes; the
-- name is the human-readable label. Work orders that existed before the
-- registry keep their free string projectId: the work_orders column was and
-- stays a plain string, and the projects table is the registry every NEW
-- work order must reference.
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows.

CREATE TABLE IF NOT EXISTS `projects` (
  `id` text PRIMARY KEY,
  `name` text,
  `description` text,
  `created_at` datetime,
  `updated_at` datetime
);
