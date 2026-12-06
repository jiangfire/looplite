--
-- Issues (运营面重建, A5; plan D20).
--
-- One row per issue: an entry of the requirement pool, the requirement a
-- work order carries out. Work orders point back at the issue that asked
-- for them through the optional work_orders.issue_id column; the issue
-- itself is the human side of the pair — filed, moved and commented by
-- people, never driven by an agent.
--
-- Every statement is guarded, so the script may run against a database
-- that already has the tables. It writes no rows.

CREATE TABLE IF NOT EXISTS `issues` (
  `id` text PRIMARY KEY,
  `project_id` text,
  `number` integer,
  `title` text,
  `description` text,
  `status` text,
  `assignee` text,
  `version` integer,
  `created_at` datetime,
  `updated_at` datetime
);

CREATE INDEX IF NOT EXISTS `idx_issues_project` ON `issues`(`project_id`);

CREATE TABLE IF NOT EXISTS `issue_comments` (
  `id` text PRIMARY KEY,
  `issue_id` text,
  `author` text,
  `author_kind` text,
  `body` text,
  `created_at` datetime
);

CREATE INDEX IF NOT EXISTS `idx_issue_comments_issue` ON `issue_comments`(`issue_id`);

CREATE TABLE IF NOT EXISTS `issue_events` (
  `id` text PRIMARY KEY,
  `issue_id` text,
  `type` text,
  `actor` text,
  `detail` text,
  `created_at` datetime
);

CREATE INDEX IF NOT EXISTS `idx_issue_events_issue` ON `issue_events`(`issue_id`);
