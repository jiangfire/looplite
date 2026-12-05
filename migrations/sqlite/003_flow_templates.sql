-- Flow template store (流程域).
--
-- One row per published version of a flow template; the payload is the whole
-- WorkflowDefinition. One version of a template is current: the one a new
-- work order binds to. Older versions stay, so an order that locked its
-- template version (D26) keeps its acceptance baseline.
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows: the six seed templates are
-- 004_seed_flow_templates.sql.

CREATE TABLE IF NOT EXISTS `flow_template_versions` (
  `template_id` text,
  `version` integer,
  `name` text,
  `current` numeric,
  `payload` text,
  `published_by` text,
  `created_at` datetime,
  PRIMARY KEY (`template_id`,`version`)
);
CREATE INDEX IF NOT EXISTS `idx_flow_template_versions_current` ON `flow_template_versions`(`current`);
