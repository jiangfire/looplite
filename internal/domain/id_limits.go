package domain

// The ids a caller gives are bounded. The platform stores them in columns of
// a fixed width: MySQL refuses a longer value, SQLite's text column accepts
// it, and the same request would answer differently on the two databases.
//
// The widths below are the widths of those columns. A value that does not
// fit is refused, never shortened: a caller that keeps working with a
// rewritten id does not know its own data changed.
const (
	// AcceptanceIDWidth bounds the id of an acceptance condition. It is the
	// width of work_order_acceptance.id and of
	// work_order_acceptance_results.acceptance_id.
	AcceptanceIDWidth = 64
	// ReferenceIDWidth bounds the id a work order refers to: an issue id,
	// the id of the work order a defect came from, the id of the work order
	// that delivered the input, and the id of the flow template node the
	// order sits on.
	ReferenceIDWidth = 64
	// FlowTemplateIDWidth bounds the id of a flow template. It is the width
	// of work_orders.flow_template_id and of
	// flow_template_versions.template_id.
	FlowTemplateIDWidth = 128
	// ResourceIDWidth bounds the id of a resource. It is the width of
	// resource_versions.resource_id and of
	// work_order_resources.resource_id.
	ResourceIDWidth = 128
	// ProjectIDWidth bounds the project a work order belongs to. It is the
	// width of work_orders.project_id and of projects.id (A5).
	ProjectIDWidth = 128
	// TitleWidth bounds a title a caller or a template author writes: the
	// title of a work order, of an acceptance condition, of a flow
	// template and of one of its nodes, the name of a project, and the
	// name an operator gives a schedule rule. It is the width of
	// work_orders.title, work_order_acceptance.title,
	// flow_template_versions.name, work_order_node_snapshots.name,
	// projects.name and schedule_rules.name.
	TitleWidth = 255
	// CronWidth bounds the schedule expression an operator writes into a
	// schedule rule. It is the width of schedule_rules.cron.
	CronWidth = 128
	// OutputKindWidth bounds the kind of a delivered artifact a caller
	// files. It is the width of work_order_outputs.kind.
	OutputKindWidth = 32
	// OutputURLWidth bounds the url of a delivered artifact a caller
	// files. It is the width of work_order_outputs.url.
	OutputURLWidth = 1024
	// ClaimantWidth bounds the claimant a human names in a claim: the
	// holder an order changes hands to. It is the width of
	// work_orders.claimed_by, and of work_order_events.actor, which
	// records the same value on the timeline.
	ClaimantWidth = 128
	// TokenNameWidth bounds the name a caller gives a personal access
	// token. It is the width of api_tokens.name. It is deliberately not
	// the claimant constant: a token name is a label a caller makes up, a
	// claimant is another login — tightening one must not tighten the
	// other.
	TokenNameWidth = 128
	// LoginNameWidth bounds the strings of the account surface: the login
	// name, the Chinese name, the department name and the actor that
	// disabled an account. It is the width of users.login_name,
	// users.chinese_name, users.dept_name and users.disabled_by.
	LoginNameWidth = 128
	// PreviewSourcePathWidth bounds the source directory the preview
	// contract of a template names inside the uploaded bundle. It is the
	// width of work_order_previews.source_path.
	PreviewSourcePathWidth = 1024
	// PreviewEntryFileWidth bounds the entry document the preview contract
	// of a template names. It is the width of
	// work_order_previews.entry_file.
	PreviewEntryFileWidth = 512
	// PreviewKindWidth bounds the kind the preview contract of a template
	// declares. It is the width of work_order_previews.kind.
	PreviewKindWidth = 32
)
