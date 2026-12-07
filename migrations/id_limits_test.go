package migrations

// The contract limits the ids a caller gives, and the columns that hold
// them have a width. The promise the contract makes must fit the column: a
// contract that allows a longer value than the column holds would promise
// something the MySQL database refuses and the SQLite one accepts, and the
// same request would answer differently on the two databases.
//
// So the three are held together here: the contract, the width the platform
// enforces (the constants of internal/domain, which the API and the
// template validation use), and the width the columns declare. The table
// below is the gate.

import (
	"strings"
	"testing"

	"looplite/docs/api"
	"looplite/internal/domain"

	"github.com/goccy/go-yaml"
)

// callerIDLimits are the id fields a caller gives, the column each one lands
// in and the width the platform enforces on it.
var callerIDLimits = []struct {
	// location is where the contract declares the limit: a property of a
	// component schema, or a property of the body of an operation.
	location string
	// column is the column the value lands in.
	column string
	// width is the width the platform enforces.
	width int
}{
	{"AcceptanceItem.id", "work_order_acceptance.id", domain.AcceptanceIDWidth},
	{"AcceptanceItem.title", "work_order_acceptance.title", domain.TitleWidth},
	{"AcceptanceResult.acceptanceId", "work_order_acceptance_results.acceptance_id", domain.AcceptanceIDWidth},
	{"WorkOrderOutput.kind", "work_order_outputs.kind", domain.OutputKindWidth},
	{"WorkOrderOutput.title", "work_order_outputs.title", domain.TitleWidth},
	{"WorkOrderOutput.url", "work_order_outputs.url", domain.OutputURLWidth},
	{"create_work_order.projectId", "work_orders.project_id", domain.ProjectIDWidth},
	{"create_work_order.title", "work_orders.title", domain.TitleWidth},
	{"create_work_order.issueId", "work_orders.issue_id", domain.ReferenceIDWidth},
	{"create_work_order.parentIssueId", "work_orders.parent_issue_id", domain.ReferenceIDWidth},
	{"create_work_order.sourceWorkOrderId", "work_orders.source_work_order_id", domain.ReferenceIDWidth},
	{"create_work_order.flowTemplateId", "work_orders.flow_template_id", domain.FlowTemplateIDWidth},
	{"update_work_order.title", "work_orders.title", domain.TitleWidth},
	{"claim_work_order.claimant", "work_orders.claimed_by", domain.ClaimantWidth},
	{"publish_resource.id", "resource_versions.resource_id", domain.ResourceIDWidth},
	{"mint_token.name", "api_tokens.name", domain.TokenNameWidth},
	{"Project.id", "projects.id", domain.ProjectIDWidth},
	{"Project.name", "projects.name", domain.TitleWidth},
	{"create_project.id", "projects.id", domain.ProjectIDWidth},
	{"create_project.name", "projects.name", domain.TitleWidth},
	{"rename_project.name", "projects.name", domain.TitleWidth},
	{"User.loginName", "users.login_name", domain.LoginNameWidth},
	{"User.chineseName", "users.chinese_name", domain.LoginNameWidth},
	{"User.deptName", "users.dept_name", domain.LoginNameWidth},
	{"create_user.loginName", "users.login_name", domain.LoginNameWidth},
	{"create_user.chineseName", "users.chinese_name", domain.LoginNameWidth},
	{"create_user.deptName", "users.dept_name", domain.LoginNameWidth},
	{"ScheduleRule.name", "schedule_rules.name", domain.TitleWidth},
	{"ScheduleRule.cron", "schedule_rules.cron", domain.CronWidth},
	{"ScheduleRule.projectId", "schedule_rules.project_id", domain.ProjectIDWidth},
	{"ScheduleRule.flowTemplateId", "schedule_rules.flow_template_id", domain.FlowTemplateIDWidth},
	{"ScheduleRule.title", "schedule_rules.title", domain.TitleWidth},
	{"create_schedule_rule.name", "schedule_rules.name", domain.TitleWidth},
	{"create_schedule_rule.cron", "schedule_rules.cron", domain.CronWidth},
	{"create_schedule_rule.projectId", "schedule_rules.project_id", domain.ProjectIDWidth},
	{"create_schedule_rule.flowTemplateId", "schedule_rules.flow_template_id", domain.FlowTemplateIDWidth},
	{"create_schedule_rule.title", "schedule_rules.title", domain.TitleWidth},
	{"update_schedule_rule.name", "schedule_rules.name", domain.TitleWidth},
	{"update_schedule_rule.cron", "schedule_rules.cron", domain.CronWidth},
	{"update_schedule_rule.projectId", "schedule_rules.project_id", domain.ProjectIDWidth},
	{"update_schedule_rule.flowTemplateId", "schedule_rules.flow_template_id", domain.FlowTemplateIDWidth},
	{"update_schedule_rule.title", "schedule_rules.title", domain.TitleWidth},
	{"Issue.projectId", "issues.project_id", domain.ProjectIDWidth},
	{"Issue.title", "issues.title", domain.TitleWidth},
	{"Issue.assignee", "issues.assignee", domain.LoginNameWidth},
	{"IssueComment.author", "issue_comments.author", domain.LoginNameWidth},
	{"IssueEvent.actor", "issue_events.actor", domain.LoginNameWidth},
	{"create_issue.projectId", "issues.project_id", domain.ProjectIDWidth},
	{"create_issue.title", "issues.title", domain.TitleWidth},
	{"create_issue.assignee", "issues.assignee", domain.LoginNameWidth},
	{"patch_issue.title", "issues.title", domain.TitleWidth},
	{"patch_issue.assignee", "issues.assignee", domain.LoginNameWidth},
	// A-MENTIONS: the only caller-facing string the inbox carries is the
	// recipient login; ids are minted by the comment write path.
	{"Notification.recipient", "notifications.recipient", domain.LoginNameWidth},
}

// templateContentLimits are the widths of what a template carries: the
// template gate (workflow.ValidateTemplate) refuses a longer value at
// publish, so no contract parameter is involved — the columns and the
// widths the gate enforces are held together here.
var templateContentLimits = []struct {
	column string
	width  int
}{
	{"flow_template_versions.template_id", domain.FlowTemplateIDWidth},
	{"flow_template_versions.name", domain.TitleWidth},
	{"work_order_node_snapshots.name", domain.TitleWidth},
	{"work_order_resources.resource_id", domain.ResourceIDWidth},
	{"work_order_previews.kind", domain.PreviewKindWidth},
	{"work_order_previews.source_path", domain.PreviewSourcePathWidth},
	{"work_order_previews.entry_file", domain.PreviewEntryFileWidth},
}

// The contract must not promise a longer value than the column holds, and
// the width the platform enforces must be the width the contract declares.
func TestTheContractLimitsFitTheColumns(t *testing.T) {
	document := parseContract(t)
	scripts, err := Scripts(DialectMySQL)
	if err != nil {
		t.Fatal(err)
	}
	schema := parseScripts(t, scripts)
	sizes := modelColumnSizes(t)
	for _, limit := range callerIDLimits {
		declared, found := contractLimit(document, limit.location)
		if !found {
			t.Errorf("the contract does not limit the field %q", limit.location)
			continue
		}
		if declared != limit.width {
			t.Errorf("the contract limits the field %q to %d characters, the platform enforces %d",
				limit.location, declared, limit.width)
		}
		table, column := splitBoundName(limit.column)
		inScripts := false
		for _, spec := range schema.tables {
			if spec.name != table {
				continue
			}
			spec := findColumn(spec, column)
			if spec == nil {
				continue
			}
			inScripts = true
			capacity := capacityOf(spec.declared)
			if capacity > 0 && capacity < limit.width {
				t.Errorf("the column %q holds %d characters, the contract limits the field %q to %d",
					limit.column, capacity, limit.location, limit.width)
			}
		}
		if !inScripts {
			t.Errorf("the table names the column %q, but no script declares it", limit.column)
		}
		inModels := false
		for name, columns := range sizes {
			if name != table {
				continue
			}
			size, found := columns[column]
			if !found {
				continue
			}
			inModels = true
			if size < limit.width {
				t.Errorf("the row model declares the column %q %d characters, the contract limits the field %q to %d",
					limit.column, size, limit.location, limit.width)
			}
		}
		if !inModels {
			t.Errorf("the table names the column %q, but no row model declares it", limit.column)
		}
	}
	// The contract declares no other limit: a limit that is not in the table
	// above is a limit nobody holds against the schema.
	if count := countMaxLength(document); count != len(callerIDLimits) {
		t.Errorf("the contract declares %d length limits, the table names %d", count, len(callerIDLimits))
	}
}

// TestTheTemplateLimitsFitTheColumns holds the widths the template gate
// enforces against the columns: what a template carries has no contract
// parameter, but it lands in columns all the same, and the gate has to
// refuse what a column cannot take.
func TestTheTemplateLimitsFitTheColumns(t *testing.T) {
	scripts, err := Scripts(DialectMySQL)
	if err != nil {
		t.Fatal(err)
	}
	schema := parseScripts(t, scripts)
	sizes := modelColumnSizes(t)
	for _, limit := range templateContentLimits {
		table, column := splitBoundName(limit.column)
		inScripts := false
		for _, spec := range schema.tables {
			if spec.name != table {
				continue
			}
			spec := findColumn(spec, column)
			if spec == nil {
				continue
			}
			inScripts = true
			capacity := capacityOf(spec.declared)
			if capacity > 0 && capacity < limit.width {
				t.Errorf("the column %q holds %d characters, the template gate enforces %d",
					limit.column, capacity, limit.width)
			}
		}
		if !inScripts {
			t.Errorf("the template gate names the column %q, but no script declares it", limit.column)
		}
		inModels := false
		for name, columns := range sizes {
			if name != table {
				continue
			}
			size, found := columns[column]
			if !found {
				continue
			}
			inModels = true
			if size < limit.width {
				t.Errorf("the row model declares the column %q %d characters, the template gate enforces %d",
					limit.column, size, limit.width)
			}
		}
		if !inModels {
			t.Errorf("the template gate names the column %q, but no row model declares it", limit.column)
		}
	}
}

// parseContract reads the API contract.
func parseContract(t *testing.T) map[string]any {
	t.Helper()
	document := map[string]any{}
	if err := yaml.Unmarshal(apidocs.OpenAPI, &document); err != nil {
		t.Fatalf("the contract does not parse: %v", err)
	}
	return document
}

// contractLimit reads the length limit the contract declares at a location.
// A location is "<component>.<property>" for a property of a component
// schema, or "<operationId>.<property>" for a property of the body of an
// operation.
func contractLimit(document map[string]any, location string) (int, bool) {
	prefix, property, _ := strings.Cut(location, ".")
	if prefix == "" || property == "" {
		return 0, false
	}
	components, _ := document["components"].(map[string]any)
	schemas, _ := components["schemas"].(map[string]any)
	if schema, found := schemas[prefix].(map[string]any); found {
		properties, _ := schema["properties"].(map[string]any)
		field, _ := properties[property].(map[string]any)
		return maxLengthOf(field)
	}
	paths, _ := document["paths"].(map[string]any)
	for _, item := range paths {
		route, _ := item.(map[string]any)
		for _, raw := range route {
			operation, _ := raw.(map[string]any)
			if operation["operationId"] != prefix {
				continue
			}
			body, _ := operation["requestBody"].(map[string]any)
			content, _ := body["content"].(map[string]any)
			media, _ := content["application/json"].(map[string]any)
			schema, _ := media["schema"].(map[string]any)
			properties, _ := schema["properties"].(map[string]any)
			field, _ := properties[property].(map[string]any)
			return maxLengthOf(field)
		}
	}
	return 0, false
}

// maxLengthOf reads the length limit of one field, if it declares one.
func maxLengthOf(field map[string]any) (int, bool) {
	raw, found := field["maxLength"]
	if !found {
		return 0, false
	}
	switch limit := raw.(type) {
	case int:
		return limit, true
	case int64:
		return int(limit), true
	case uint64:
		return int(limit), true
	case float64:
		return int(limit), true
	}
	return 0, false
}

// countMaxLength counts the length limits the contract declares.
func countMaxLength(node any) int {
	count := 0
	switch value := node.(type) {
	case map[string]any:
		for key, item := range value {
			if key == "maxLength" {
				count++
				continue
			}
			count += countMaxLength(item)
		}
	case []any:
		for _, item := range value {
			count += countMaxLength(item)
		}
	}
	return count
}
