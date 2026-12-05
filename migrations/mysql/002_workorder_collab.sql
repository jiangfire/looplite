-- Collaboration surface of the work order domain (规格二), MySQL 8.
--
-- The MySQL twin of migrations/sqlite/002_workorder_collab.sql. The
-- discussion thread, the timeline, the per-condition verdicts and the
-- watchers of a work order. The outputs of a work order already exist in the
-- baseline (work_order_outputs); the remaining three pieces live on the work
-- order itself (the Outputs snapshot field) or in its status (blocked).
--
-- Every statement is guarded, so the script may run against a database that
-- already has the tables. It writes no rows.
--
-- Every table declares its engine and its character set: a table does not
-- inherit the character set of the connection, so a database created with
-- another default would cut a Chinese character or an emoji short.

CREATE TABLE IF NOT EXISTS `work_order_comments` (
  `id` varchar(64) NOT NULL,
  `work_order_id` varchar(64),
  `author` varchar(128),
  `author_kind` varchar(32),
  `body` longtext,
  `mentions` longtext,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_work_order_comments_order` (`work_order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_events` (
  `id` varchar(64) NOT NULL,
  `work_order_id` varchar(64),
  `type` varchar(32),
  `actor` varchar(128),
  `node_id` varchar(64),
  `detail` longtext,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_work_order_events_order` (`work_order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_acceptance_results` (
  `work_order_id` varchar(64) NOT NULL,
  `acceptance_id` varchar(64) NOT NULL,
  `judge` varchar(32) NOT NULL,
  `verdict` varchar(32),
  `note` longtext,
  `judged_at` datetime(3) NULL,
  PRIMARY KEY (`work_order_id`,`acceptance_id`,`judge`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_watchers` (
  `work_order_id` varchar(64) NOT NULL,
  `watcher` varchar(128) NOT NULL,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`work_order_id`,`watcher`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

