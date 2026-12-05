-- Seed resources: the resources the seed flow templates declare, plus one
-- skill and one MCP server definition so every resource type has a starting
-- point. Contents are vendor-neutral and opaque to the platform (D32): it
-- stores and hands them out, it never installs or runs them.
--
-- The two CLI configurations are the ones the seed templates reference
-- (go-toolchain, node-toolchain); a claim of a seeded template resolves them
-- to the versions locked here.
--
-- Idempotent: the primary key carries the row; a re-run of the seed
-- hits the duplicate and changes nothing (ON DUPLICATE KEY UPDATE with a
-- no-op assignment, which absorbs the duplicate and nothing else).

INSERT INTO `resource_versions` (`type`,`resource_id`,`version`,`current`,`content`,`probe_result`,`published_by`,`created_at`) VALUES
('cli_config','go-toolchain',1,1,'{"toolchain":"go","goVersion":"1.23","env":{"GOFLAGS":"-mod=mod","CGO_ENABLED":"0"},"checks":["go build ./...","go vet ./...","go test ./..."]}',NULL,'system:seed','2026-12-05 00:00:00'),
('cli_config','node-toolchain',1,1,'{"toolchain":"node","nodeVersion":"22","packageManager":"npm","checks":["npm run build","npm test"]}',NULL,'system:seed','2026-12-05 00:00:00'),
('skill','review-checklist',1,1,'{"files":[{"path":"checklist.md","content":"# 交付自检清单\\n\\n- 需求边界与验收口径已写明\\n- 构建与单测通过,证据已附\\n- 每条验收条件都有自评与证据链接\\n- 产出物链接已登记到工单产出\\n"}]}',NULL,'system:seed','2026-12-05 00:00:00'),
('mcp_server','filesystem',1,1,'{"name":"filesystem","transport":"stdio","command":"npx","args":["-y","@modelcontextprotocol/server-filesystem","."],"note":"示例定义:按部署需要改参数后重新发布版本"}',NULL,'system:seed','2026-12-05 00:00:00') ON DUPLICATE KEY UPDATE `type`=`type`,`resource_id`=`resource_id`,`version`=`version`;
