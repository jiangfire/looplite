-- Flow template store (流程域), MySQL 8.
--
-- The MySQL twin of migrations/sqlite/003_flow_templates.sql. One row per
-- published version of a flow template; the payload is the whole
-- WorkflowDefinition. One version of a template is current: the one a new
-- work order binds to. Older versions stay, so an order that locked its
-- template version (D26) keeps its acceptance baseline.
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows: the six seed templates are
-- 004_seed_flow_templates.sql.

CREATE TABLE IF NOT EXISTS `flow_template_versions` (
  `template_id` varchar(64) NOT NULL,
  `version` bigint NOT NULL,
  `name` varchar(255),
  `current` boolean,
  `payload` longtext,
  `published_by` varchar(64),
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`template_id`,`version`),
  KEY `idx_flow_template_versions_current` (`current`)
);
