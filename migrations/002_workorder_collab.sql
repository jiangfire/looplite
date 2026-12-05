-- Collaboration surface of the work order domain (规格二).
--
-- The discussion thread, the timeline, the per-condition verdicts and the
-- watchers of a work order. The outputs of a work order already exist in the
-- baseline (work_order_outputs); the remaining three pieces live on the work
-- order itself (the Outputs snapshot field) or in its status (blocked).
--
-- Every statement is guarded, so the script may run against a database that
-- already has the tables. It writes no rows.

CREATE TABLE IF NOT EXISTS `work_order_comments` (
  `id` text PRIMARY KEY,
  `work_order_id` text,
  `author` text,
  `author_kind` text,
  `body` text,
  `mentions` text,
  `created_at` datetime
);
CREATE INDEX IF NOT EXISTS `idx_work_order_comments_order` ON `work_order_comments`(`work_order_id`);

CREATE TABLE IF NOT EXISTS `work_order_events` (
  `id` text PRIMARY KEY,
  `work_order_id` text,
  `type` text,
  `actor` text,
  `node_id` text,
  `detail` text,
  `created_at` datetime
);
CREATE INDEX IF NOT EXISTS `idx_work_order_events_order` ON `work_order_events`(`work_order_id`);

CREATE TABLE IF NOT EXISTS `work_order_acceptance_results` (
  `work_order_id` text,
  `acceptance_id` text,
  `judge` text,
  `verdict` text,
  `note` text,
  `judged_at` datetime,
  PRIMARY KEY (`work_order_id`,`acceptance_id`,`judge`)
);

CREATE TABLE IF NOT EXISTS `work_order_watchers` (
  `work_order_id` text,
  `watcher` text,
  `created_at` datetime,
  PRIMARY KEY (`work_order_id`,`watcher`)
);
