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
	// of work_orders.flow_template_id.
	FlowTemplateIDWidth = 128
	// ResourceIDWidth bounds the id of a resource. It is the width of
	// resource_versions.resource_id.
	ResourceIDWidth = 128
)
