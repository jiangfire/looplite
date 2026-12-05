-- Baseline schema of LoopLite (MySQL 8).
--
-- The MySQL twin of migrations/sqlite/001_baseline.sql: same tables, same
-- columns, same keys. The types are the ones the MySQL dialect of gorm
-- produces (bigint, varchar(n), longtext, longblob, boolean, datetime(3)),
-- so a schema installed from this script and a schema installed by the
-- service's incremental DDL describe the same database.
--
-- The script may run against a database that already has the tables: every
-- statement is guarded, so a second run changes nothing. It writes no rows:
-- the seed data of a deployment is a script of its own.
--
-- The indexes live inside the CREATE TABLE statements, because MySQL 8 has
-- no CREATE INDEX IF NOT EXISTS — an index that is part of the table is
-- created with the table and guarded by the same IF NOT EXISTS.
--
-- Every table declares its engine and its character set: a table does not
-- inherit the character set of the connection, so a database created with
-- another default would cut a Chinese character or an emoji short.

CREATE TABLE IF NOT EXISTS `users` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `staff_id` bigint,
  `login_name` varchar(128),
  `chinese_name` varchar(128),
  `dept_id` bigint,
  `dept_name` varchar(128),
  `platform_role` varchar(32),
  `disabled_at` datetime(3) NULL,
  `disabled_by` varchar(128) NOT NULL DEFAULT '',
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_users_login` (`login_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `local_accounts` (
  `user_id` bigint NOT NULL,
  `credential_sealed` longtext,
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `api_tokens` (
  `id` varchar(64) NOT NULL,
  `user_id` bigint,
  `name` varchar(128),
  `prefix` varchar(24),
  `token_hash` varchar(64),
  `sealed_token` longtext,
  `last_used_at` datetime(3) NULL,
  `expires_at` datetime(3) NULL,
  `created_at` datetime(3) NULL,
  `revoked_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_api_tokens_user` (`user_id`),
  UNIQUE KEY `uq_api_tokens_hash` (`token_hash`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_orders` (
  `id` varchar(64) NOT NULL,
  `project_id` varchar(128),
  `number` bigint,
  `title` varchar(255),
  `requirement` longtext,
  `issue_id` varchar(64),
  `parent_issue_id` varchar(64),
  `source_work_order_id` varchar(64),
  `related_work_order_ids` longtext,
  `flow_template_id` varchar(128),
  `flow_template_version` bigint,
  `flow_node_id` varchar(64),
  `status` varchar(32),
  `version` bigint,
  `claimed_by` varchar(128),
  `claimed_at` datetime(3) NULL,
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_work_orders_project` (`project_id`,`created_at`),
  KEY `idx_work_orders_number` (`number`),
  KEY `idx_work_orders_template` (`flow_template_id`),
  KEY `idx_work_orders_status` (`status`),
  KEY `idx_work_orders_claimed_by` (`claimed_by`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_acceptance` (
  `work_order_id` varchar(64) NOT NULL,
  `id` varchar(64) NOT NULL,
  `title` varchar(255),
  `detail` longtext,
  `required` boolean,
  `position` bigint,
  PRIMARY KEY (`work_order_id`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_resources` (
  `work_order_id` varchar(64) NOT NULL,
  `type` varchar(32) NOT NULL,
  `resource_id` varchar(128) NOT NULL,
  `version` bigint,
  PRIMARY KEY (`work_order_id`,`type`,`resource_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_outputs` (
  `work_order_id` varchar(64) NOT NULL,
  `position` bigint NOT NULL,
  `kind` varchar(32),
  `title` varchar(255),
  `url` varchar(1024),
  PRIMARY KEY (`work_order_id`,`position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_reviews` (
  `work_order_id` varchar(64) NOT NULL,
  `decision` varchar(32),
  `reviewer` varchar(128),
  `note` longtext,
  `reviewed_at` datetime(3) NULL,
  PRIMARY KEY (`work_order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_node_snapshots` (
  `work_order_id` varchar(64) NOT NULL,
  `node_id` varchar(64),
  `name` varchar(255),
  `type` varchar(32),
  `role_prompt` longtext,
  `node_prompt` longtext,
  `task_prompt` longtext,
  `acceptance` longtext,
  `gates` longtext,
  `required_resources` longtext,
  `remaining_gates` longtext,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`work_order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `schedule_rules` (
  `id` varchar(64) NOT NULL,
  `name` varchar(255),
  `cron` varchar(128),
  `enabled` boolean,
  `project_id` varchar(128),
  `flow_template_id` varchar(128),
  `title` varchar(255),
  `requirement` longtext,
  `acceptance` longtext,
  `next_run` datetime(3) NULL,
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_schedule_rules_due` (`next_run`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `work_order_previews` (
  `id` varchar(64) NOT NULL,
  `work_order_id` varchar(64),
  `project_id` varchar(128),
  `kind` varchar(32),
  `status` varchar(32),
  `source_path` varchar(1024),
  `storage_key` varchar(1024),
  `content_sha256` varchar(64),
  `compressed_size` bigint,
  `expanded_size` bigint,
  `file_count` bigint,
  `entry_file` varchar(512),
  `spa_fallback` boolean,
  `backend_url` varchar(1024),
  `error_text` longtext,
  `upload_token_hash` varchar(64),
  `upload_max_bytes` bigint,
  `upload_expires_at` datetime(3) NULL,
  `last_accessed_at` datetime(3) NULL,
  `expires_at` datetime(3) NULL,
  `created_at` datetime(3) NULL,
  `updated_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_work_order_previews_order` (`work_order_id`),
  KEY `idx_work_order_previews_project` (`project_id`,`created_at`),
  KEY `idx_work_order_previews_status_expiry` (`status`,`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `preview_sessions` (
  `id` varchar(64) NOT NULL,
  `preview_id` varchar(64),
  `token_hash` varchar(64),
  `backend_url` varchar(1024),
  `expires_at` datetime(3) NULL,
  `created_at` datetime(3) NULL,
  `last_accessed_at` datetime(3) NULL,
  `revoked_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_preview_sessions_preview` (`preview_id`),
  UNIQUE KEY `uq_preview_sessions_hash` (`token_hash`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;


CREATE TABLE IF NOT EXISTS `preview_blobs` (
  `sha256` varchar(64) NOT NULL,
  `content` longblob,
  `size` bigint,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`sha256`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

