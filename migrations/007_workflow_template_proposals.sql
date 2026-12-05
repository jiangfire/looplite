--
-- Self-optimization proposal records (流程域, A3).
--
-- One row per suggested template change, immutable: a decision or a rollback
-- fills the dedicated columns, nothing is rewritten. The row carries the
-- full history the human gate reads: the risk verdict of the rule engine,
-- the offline evaluation, the metric baseline of the template, the status
-- and — once the change took effect — the produced version and any rollback.
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows.

CREATE TABLE IF NOT EXISTS `workflow_template_proposals` (
  `id` text,
  `template_id` text,
  `base_version` integer,
  `proposed_version` integer,
  `instruction` text,
  `new_definition` text,
  `baseline` text,
  `risk` text,
  `evaluation` text,
  `status` text,
  `status_reason` text,
  `proposed_by` text,
  `decided_by` text,
  `decision_note` text,
  `rollback` text,
  `decided_at` datetime,
  `observed_until` datetime,
  `created_at` datetime,
  PRIMARY KEY (`id`)
);
CREATE INDEX IF NOT EXISTS `idx_workflow_template_proposals_template` ON `workflow_template_proposals`(`template_id`);
CREATE INDEX IF NOT EXISTS `idx_workflow_template_proposals_status` ON `workflow_template_proposals`(`status`);
