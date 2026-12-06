--
-- Issues (运营面重建, A5; plan D20), MySQL 8.
--
-- The MySQL twin of migrations/sqlite/010_issues.sql. One row per issue: an
-- entry of the requirement pool, the requirement a work order carries out.
-- Work orders point back at the issue that asked for them through the
-- optional work_orders.issue_id column; the issue itself is the human side
-- of the pair — filed, moved and commented by people, never driven by an
-- agent.
--
-- Every statement is guarded, so the script may run against a database
-- that already has the tables. It writes no rows.
--
-- Every table declares its engine and its character set: a table does not
-- inherit the character set of the connection, so a database created with
-- another default would cut a Chinese character or an emoji short.

CREATE TABLE IF NOT EXISTS `issues` (
  `id` varchar(64) NOT NULL,
  `project_id` varchar(128),
  `number` bigint,
  `title` varchar(255),
  `description` longtext,
  `status` varchar(32),
  `assignee` varchar(128),
  `version` bigint,
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_issues_project` (`project_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `issue_comments` (
  `id` varchar(64) NOT NULL,
  `issue_id` varchar(64),
  `author` varchar(128),
  `author_kind` varchar(32),
  `body` longtext,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_issue_comments_issue` (`issue_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `issue_events` (
  `id` varchar(64) NOT NULL,
  `issue_id` varchar(64),
  `type` varchar(32),
  `actor` varchar(128),
  `detail` longtext,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_issue_events_issue` (`issue_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
