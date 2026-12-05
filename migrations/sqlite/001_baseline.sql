-- Baseline schema of LoopLite.
--
-- The platform stores a work order, the accounts that own it, the tokens they
-- authenticate with, the rules that generate work orders and the previews a
-- work order delivers. This script creates that schema in a database that is
-- still empty.
--
-- The script may run against a database that already has the tables: every
-- statement is guarded, so a second run changes nothing. It writes no rows:
-- the seed data of a deployment is a script of its own.
--
-- The types follow SQLite, the primary store (D3). A MySQL deployment writes
-- the same tables in MySQL syntax; the incremental DDL of the service covers
-- whatever a deployment is missing.

CREATE TABLE IF NOT EXISTS `users` (
  `id` integer PRIMARY KEY AUTOINCREMENT,
  `staff_id` integer,
  `login_name` text,
  `chinese_name` text,
  `dept_id` integer,
  `dept_name` text,
  `platform_role` text,
  `disabled_at` datetime,
  `disabled_by` text NOT NULL DEFAULT '',
  `created_at` datetime,
  `updated_at` datetime
);
CREATE UNIQUE INDEX IF NOT EXISTS `uq_users_login` ON `users`(`login_name`);

CREATE TABLE IF NOT EXISTS `local_accounts` (
  `user_id` integer PRIMARY KEY,
  `credential_sealed` text,
  `created_at` datetime,
  `updated_at` datetime
);

CREATE TABLE IF NOT EXISTS `api_tokens` (
  `id` text PRIMARY KEY,
  `user_id` integer,
  `name` text,
  `prefix` text,
  `token_hash` text,
  `sealed_token` text,
  `last_used_at` datetime,
  `expires_at` datetime,
  `created_at` datetime,
  `revoked_at` datetime
);
CREATE INDEX IF NOT EXISTS `idx_api_tokens_user` ON `api_tokens`(`user_id`);
CREATE UNIQUE INDEX IF NOT EXISTS `uq_api_tokens_hash` ON `api_tokens`(`token_hash`);

CREATE TABLE IF NOT EXISTS `work_orders` (
  `id` text PRIMARY KEY,
  `project_id` text,
  `number` integer,
  `title` text,
  `requirement` text,
  `issue_id` text,
  `parent_issue_id` text,
  `source_work_order_id` text,
  `related_work_order_ids` text,
  `flow_template_id` text,
  `flow_template_version` integer,
  `flow_node_id` text,
  `status` text,
  `version` integer,
  `claimed_by` text,
  `claimed_at` datetime,
  `created_at` datetime,
  `updated_at` datetime
);
CREATE INDEX IF NOT EXISTS `idx_work_orders_project` ON `work_orders`(`project_id`,`created_at`);
CREATE INDEX IF NOT EXISTS `idx_work_orders_number` ON `work_orders`(`number`);
CREATE INDEX IF NOT EXISTS `idx_work_orders_template` ON `work_orders`(`flow_template_id`);
CREATE INDEX IF NOT EXISTS `idx_work_orders_status` ON `work_orders`(`status`);
CREATE INDEX IF NOT EXISTS `idx_work_orders_claimed_by` ON `work_orders`(`claimed_by`);

CREATE TABLE IF NOT EXISTS `work_order_acceptance` (
  `work_order_id` text,
  `id` text,
  `title` text,
  `detail` text,
  `required` numeric,
  `position` integer,
  PRIMARY KEY (`work_order_id`,`id`)
);

CREATE TABLE IF NOT EXISTS `work_order_resources` (
  `work_order_id` text,
  `type` text,
  `resource_id` text,
  `version` integer,
  PRIMARY KEY (`work_order_id`,`type`,`resource_id`)
);

CREATE TABLE IF NOT EXISTS `work_order_outputs` (
  `work_order_id` text,
  `position` integer,
  `kind` text,
  `title` text,
  `url` text,
  PRIMARY KEY (`work_order_id`,`position`)
);

CREATE TABLE IF NOT EXISTS `work_order_reviews` (
  `work_order_id` text PRIMARY KEY,
  `decision` text,
  `reviewer` text,
  `note` text,
  `reviewed_at` datetime
);

CREATE TABLE IF NOT EXISTS `work_order_node_snapshots` (
  `work_order_id` text PRIMARY KEY,
  `node_id` text,
  `name` text,
  `type` text,
  `role_prompt` text,
  `node_prompt` text,
  `task_prompt` text,
  `acceptance` text,
  `gates` text,
  `required_resources` text,
  `remaining_gates` text,
  `created_at` datetime
);

CREATE TABLE IF NOT EXISTS `schedule_rules` (
  `id` text PRIMARY KEY,
  `name` text,
  `cron` text,
  `enabled` numeric,
  `project_id` text,
  `flow_template_id` text,
  `title` text,
  `requirement` text,
  `acceptance` text,
  `next_run` datetime,
  `created_at` datetime,
  `updated_at` datetime
);
CREATE INDEX IF NOT EXISTS `idx_schedule_rules_due` ON `schedule_rules`(`next_run`);

CREATE TABLE IF NOT EXISTS `work_order_previews` (
  `id` text PRIMARY KEY,
  `work_order_id` text,
  `project_id` text,
  `kind` text,
  `status` text,
  `source_path` text,
  `storage_key` text,
  `content_sha256` text,
  `compressed_size` integer,
  `expanded_size` integer,
  `file_count` integer,
  `entry_file` text,
  `spa_fallback` numeric,
  `backend_url` text,
  `error_text` text,
  `upload_token_hash` text,
  `upload_max_bytes` integer,
  `upload_expires_at` datetime,
  `last_accessed_at` datetime,
  `expires_at` datetime,
  `created_at` datetime,
  `updated_at` datetime
);
CREATE UNIQUE INDEX IF NOT EXISTS `uq_work_order_previews_order` ON `work_order_previews`(`work_order_id`);
CREATE INDEX IF NOT EXISTS `idx_work_order_previews_project` ON `work_order_previews`(`project_id`,`created_at`);
CREATE INDEX IF NOT EXISTS `idx_work_order_previews_status_expiry` ON `work_order_previews`(`status`,`expires_at`);

CREATE TABLE IF NOT EXISTS `preview_sessions` (
  `id` text PRIMARY KEY,
  `preview_id` text,
  `token_hash` text,
  `backend_url` text,
  `expires_at` datetime,
  `created_at` datetime,
  `last_accessed_at` datetime,
  `revoked_at` datetime
);
CREATE INDEX IF NOT EXISTS `idx_preview_sessions_preview` ON `preview_sessions`(`preview_id`);
CREATE UNIQUE INDEX IF NOT EXISTS `uq_preview_sessions_hash` ON `preview_sessions`(`token_hash`);

CREATE TABLE IF NOT EXISTS `preview_blobs` (
  `sha256` text PRIMARY KEY,
  `content` blob,
  `size` integer,
  `created_at` datetime
);
