-- Resource repository store (规格三), MySQL 8.
--
-- The MySQL twin of migrations/sqlite/005_resources.sql. One row per
-- published version of a resource: a CLI configuration fragment, a skill
-- file tree or an MCP server definition. The platform stores the content
-- opaquely and never installs or runs it (D32). One version of a resource
-- is current: the one a new claim locks in (D23).
--
-- Every statement is guarded, so the script may run against a database that
-- already has the table. It writes no rows: the seed resources are
-- 006_seed_resources.sql.

CREATE TABLE IF NOT EXISTS `resource_versions` (
  `type` varchar(32) NOT NULL,
  `resource_id` varchar(64) NOT NULL,
  `version` bigint NOT NULL,
  `current` boolean,
  `content` longtext,
  `probe_result` longtext,
  `published_by` varchar(64),
  `created_at` datetime(3) NULL,
  PRIMARY KEY (`type`,`resource_id`,`version`),
  KEY `idx_resource_versions_current` (`current`)
);
