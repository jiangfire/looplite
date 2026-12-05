-- Self-optimization proposal records (流程域, A3), MySQL 8.
--
-- The MySQL twin of migrations/sqlite/007_workflow_template_proposals.sql.
-- One row per suggested template change, immutable: a decision or a rollback
-- fills the dedicated columns, nothing is rewritten. The row carries the
-- full history the human gate reads: the risk verdict of the rule engine,
-- the offline evaluation, the metric baseline of the template, the status
-- and — once the change took effect — the produced version and any rollback.
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows.
--
-- Every table declares its engine and its character set: a table does not
-- inherit the character set of the connection, so a database created with
-- another default would cut a Chinese character or an emoji short.

CREATE TABLE IF NOT EXISTS `workflow_template_proposals` (
  `id` varchar(64) NOT NULL,
  `template_id` varchar(128),
  `base_version` bigint,
  `proposed_version` bigint,
  `instruction` longtext,
  `new_definition` longtext,
  `baseline` longtext,
  `risk` longtext,
  `evaluation` longtext,
  `status` varchar(32),
  `status_reason` varchar(64),
  `proposed_by` varchar(128),
  `decided_by` varchar(128),
  `decision_note` longtext,
  `rollback` longtext,
  `decided_at` datetime(3) NULL,
  `observed_until` datetime(3) NULL,
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`id`),
  KEY `idx_workflow_template_proposals_template` (`template_id`),
  KEY `idx_workflow_template_proposals_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

