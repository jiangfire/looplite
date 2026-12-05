-- Resource repository store (规格三).
--
-- One row per published version of a resource: a CLI configuration fragment,
-- a skill file tree or an MCP server definition. The platform stores the
-- content opaquely and never installs or runs it (D32). One version of a
-- resource is current: the one a new claim locks in (D23).
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows: the seed resources are
-- 006_seed_resources.sql.

CREATE TABLE IF NOT EXISTS `resource_versions` (
  `type` text,
  `resource_id` text,
  `version` integer,
  `current` numeric,
  `content` text,
  `probe_result` text,
  `published_by` text,
  `created_at` datetime,
  PRIMARY KEY (`type`,`resource_id`,`version`)
);
CREATE INDEX IF NOT EXISTS `idx_resource_versions_current` ON `resource_versions`(`current`);
