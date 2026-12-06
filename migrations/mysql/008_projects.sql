--
-- Projects (运营面重建, A5), MySQL 8.
--
-- The MySQL twin of migrations/sqlite/008_projects.sql. One row per project:
-- the delivery unit a work order belongs to. The id is chosen by the
-- platform admin who opens the project and never changes; the name is the
-- human-readable label. Work orders that existed before the registry keep
-- their free string projectId: the work_orders column was and stays a plain
-- string, and the projects table is the registry every NEW work order must
-- reference.
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows.
--
-- Every table declares its engine and its character set: a table does not
-- inherit the character set of the connection, so a database created with
-- another default would cut a Chinese character or an emoji short.

CREATE TABLE IF NOT EXISTS `projects` (
  `id` varchar(128) NOT NULL,
  `name` varchar(255),
  `description` longtext,
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
