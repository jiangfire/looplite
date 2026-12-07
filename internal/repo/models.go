package repo

import "time"

// gorm row models. They describe the physical tables: the columns that are
// filtered on or compared are real columns, everything else lives in a JSON
// payload column.
//
// Time fields are deliberately named Created/Updated (not CreatedAt/UpdatedAt)
// so gorm never auto-fills them; every writer sets them explicitly.
//
// A payload column is a longtext. MySQL's text holds 64 KB and SQLite holds
// no limit at all, so a payload that one database accepts and the other
// refuses is a difference of meaning, not of storage. The scripts under
// migrations/ declare the same type, and the parity test holds the two
// declarations to each other.

type userRow struct {
	ID           int64      `gorm:"column:id;primaryKey;autoIncrement"`
	StaffID      int        `gorm:"column:staff_id"`
	LoginName    string     `gorm:"column:login_name;uniqueIndex:uq_users_login;size:128"`
	ChineseName  string     `gorm:"column:chinese_name;size:128"`
	DeptID       int        `gorm:"column:dept_id"`
	DeptName     string     `gorm:"column:dept_name;size:128"`
	PlatformRole string     `gorm:"column:platform_role;size:32"`
	DisabledAt   *time.Time `gorm:"column:disabled_at"`
	DisabledBy   string     `gorm:"column:disabled_by;size:128;not null;default:''"`
	Created      *time.Time `gorm:"column:created_at"`
	Updated      *time.Time `gorm:"column:updated_at"`
}

func (userRow) TableName() string { return "users" }

// localAccountRow holds the credential of an account. The value is sealed
// with the credential keyring, so a copy of the database file does not hand
// out the credentials themselves.
type localAccountRow struct {
	UserID           int64      `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	CredentialSealed string     `gorm:"column:credential_sealed;type:longtext"`
	Created          *time.Time `gorm:"column:created_at"`
	Updated          *time.Time `gorm:"column:updated_at"`
}

func (localAccountRow) TableName() string { return "local_accounts" }

type apiTokenRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	UserID      int64      `gorm:"column:user_id;index:idx_api_tokens_user"`
	Name        string     `gorm:"column:name;size:128"`
	Prefix      string     `gorm:"column:prefix;size:24"`
	TokenHash   string     `gorm:"column:token_hash;uniqueIndex:uq_api_tokens_hash;size:64"`
	SealedToken string     `gorm:"column:sealed_token;type:longtext"`
	LastUsedAt  *time.Time `gorm:"column:last_used_at"`
	ExpiresAt   *time.Time `gorm:"column:expires_at"`
	Created     time.Time  `gorm:"column:created_at"`
	RevokedAt   *time.Time `gorm:"column:revoked_at"`
}

func (apiTokenRow) TableName() string { return "api_tokens" }

// workOrderRow is the work order itself: the unit the platform hands out.
// The collections that belong to it live in their own tables, because they
// are read on their own and not only together with the order.
type workOrderRow struct {
	ID                  string     `gorm:"column:id;primaryKey;size:64"`
	ProjectID           string     `gorm:"column:project_id;index:idx_work_orders_project,priority:1;size:128"`
	Number              int        `gorm:"column:number;index:idx_work_orders_number"`
	Title               string     `gorm:"column:title;size:255"`
	Requirement         string     `gorm:"column:requirement;type:longtext"`
	IssueID             string     `gorm:"column:issue_id;size:64"`
	ParentIssueID       string     `gorm:"column:parent_issue_id;size:64"`
	SourceWorkOrderID   string     `gorm:"column:source_work_order_id;size:64"`
	RelatedWorkOrderIDs string     `gorm:"column:related_work_order_ids;type:longtext"`
	FlowTemplateID      string     `gorm:"column:flow_template_id;index:idx_work_orders_template;size:128"`
	FlowTemplateVersion int        `gorm:"column:flow_template_version"`
	FlowNodeID          string     `gorm:"column:flow_node_id;size:64"`
	Status              string     `gorm:"column:status;index:idx_work_orders_status;size:32"`
	Version             int64      `gorm:"column:version"`
	ClaimedBy           string     `gorm:"column:claimed_by;index:idx_work_orders_claimed_by;size:128"`
	ClaimedAt           *time.Time `gorm:"column:claimed_at"`
	Created             *time.Time `gorm:"column:created_at;index:idx_work_orders_project,priority:2"`
	Updated             *time.Time `gorm:"column:updated_at"`
}

func (workOrderRow) TableName() string { return "work_orders" }

// workOrderAcceptanceRow holds one acceptance condition of a work order.
type workOrderAcceptanceRow struct {
	WorkOrderID string `gorm:"column:work_order_id;primaryKey;size:64"`
	ID          string `gorm:"column:id;primaryKey;size:64"`
	Title       string `gorm:"column:title;size:255"`
	Detail      string `gorm:"column:detail;type:longtext"`
	Required    bool   `gorm:"column:required"`
	Position    int    `gorm:"column:position"`
}

func (workOrderAcceptanceRow) TableName() string { return "work_order_acceptance" }

// workOrderResourceRow holds a resource version a work order is bound to.
type workOrderResourceRow struct {
	WorkOrderID string `gorm:"column:work_order_id;primaryKey;size:64"`
	Type        string `gorm:"column:type;primaryKey;size:32"`
	ResourceID  string `gorm:"column:resource_id;primaryKey;size:128"`
	Version     int    `gorm:"column:version"`
}

func (workOrderResourceRow) TableName() string { return "work_order_resources" }

// workOrderOutputRow holds one delivered artifact of a work order.
type workOrderOutputRow struct {
	WorkOrderID string `gorm:"column:work_order_id;primaryKey;size:64"`
	Position    int    `gorm:"column:position;primaryKey"`
	Kind        string `gorm:"column:kind;size:32"`
	Title       string `gorm:"column:title;size:255"`
	URL         string `gorm:"column:url;size:1024"`
}

func (workOrderOutputRow) TableName() string { return "work_order_outputs" }

// workOrderReviewRow holds the conclusion of the manual gate.
type workOrderReviewRow struct {
	WorkOrderID string     `gorm:"column:work_order_id;primaryKey;size:64"`
	Decision    string     `gorm:"column:decision;size:32"`
	Reviewer    string     `gorm:"column:reviewer;size:128"`
	Note        string     `gorm:"column:note;type:longtext"`
	ReviewedAt  *time.Time `gorm:"column:reviewed_at"`
}

func (workOrderReviewRow) TableName() string { return "work_order_reviews" }

// workOrderNodeSnapshotRow freezes the node a work order sits on: the agent
// reads it to learn what this step is and what "done" means, even after the
// template changed.
type workOrderNodeSnapshotRow struct {
	WorkOrderID       string     `gorm:"column:work_order_id;primaryKey;size:64"`
	NodeID            string     `gorm:"column:node_id;size:64"`
	Name              string     `gorm:"column:name;size:255"`
	Type              string     `gorm:"column:type;size:32"`
	RolePrompt        string     `gorm:"column:role_prompt;type:longtext"`
	NodePrompt        string     `gorm:"column:node_prompt;type:longtext"`
	TaskPrompt        string     `gorm:"column:task_prompt;type:longtext"`
	Acceptance        string     `gorm:"column:acceptance;type:longtext"`
	Gates             string     `gorm:"column:gates;type:longtext"`
	RequiredResources string     `gorm:"column:required_resources;type:longtext"`
	RemainingGates    string     `gorm:"column:remaining_gates;type:longtext"`
	Created           *time.Time `gorm:"column:created_at"`
}

func (workOrderNodeSnapshotRow) TableName() string { return "work_order_node_snapshots" }

// flowTemplateVersionRow is one published version of a flow template. The
// payload is the whole WorkflowDefinition; the columns carry what a listing
// or a lookup filters on. One version of a template is current: the one a
// new work order binds to.
type flowTemplateVersionRow struct {
	TemplateID  string     `gorm:"column:template_id;primaryKey;size:128"`
	Version     int        `gorm:"column:version;primaryKey"`
	Name        string     `gorm:"column:name;size:255"`
	Current     bool       `gorm:"column:current;index:idx_flow_template_versions_current"`
	Payload     string     `gorm:"column:payload;type:longtext"`
	PublishedBy string     `gorm:"column:published_by;size:128"`
	Created     *time.Time `gorm:"column:created_at"`
}

func (flowTemplateVersionRow) TableName() string { return "flow_template_versions" }

// resourceVersionRow is one published version of a resource of the resource
// repository: a CLI configuration fragment, a skill file tree or an MCP
// server definition. The platform stores the content opaquely; the probe
// result of an MCP server definition is stored next to it.
type resourceVersionRow struct {
	Type        string     `gorm:"column:type;primaryKey;size:32"`
	ResourceID  string     `gorm:"column:resource_id;primaryKey;size:128"`
	Version     int        `gorm:"column:version;primaryKey"`
	Current     bool       `gorm:"column:current;index:idx_resource_versions_current"`
	Content     string     `gorm:"column:content;type:longtext"`
	ProbeResult string     `gorm:"column:probe_result;type:longtext"`
	PublishedBy string     `gorm:"column:published_by;size:128"`
	Created     *time.Time `gorm:"column:created_at"`
}

func (resourceVersionRow) TableName() string { return "resource_versions" }

// workOrderCommentRow is one message in the discussion thread of a work
// order: an agent asks, a human answers, either side can @-mention.
type workOrderCommentRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	WorkOrderID string     `gorm:"column:work_order_id;index:idx_work_order_comments_order;size:64"`
	Author      string     `gorm:"column:author;size:128"`
	AuthorKind  string     `gorm:"column:author_kind;size:32"`
	Body        string     `gorm:"column:body;type:longtext"`
	Mentions    string     `gorm:"column:mentions;type:longtext"`
	Created     *time.Time `gorm:"column:created_at"`
}

func (workOrderCommentRow) TableName() string { return "work_order_comments" }

// workOrderEventRow is one line of the timeline: who moved the order to which
// step, when. The system writes it automatically on every state change; the
// handoff event records a change of holder.
type workOrderEventRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	WorkOrderID string     `gorm:"column:work_order_id;index:idx_work_order_events_order;size:64"`
	Type        string     `gorm:"column:type;size:32"`
	Actor       string     `gorm:"column:actor;size:128"`
	NodeID      string     `gorm:"column:node_id;size:64"`
	Detail      string     `gorm:"column:detail;type:longtext"`
	Created     *time.Time `gorm:"column:created_at"`
}

func (workOrderEventRow) TableName() string { return "work_order_events" }

// workOrderAcceptanceResultRow is the verdict on one acceptance condition.
// The agent files its self-evaluation, the human files the verdict of the
// manual gate; both stay on record, so the primary key carries the judge.
type workOrderAcceptanceResultRow struct {
	WorkOrderID  string     `gorm:"column:work_order_id;primaryKey;size:64"`
	AcceptanceID string     `gorm:"column:acceptance_id;primaryKey;size:64"`
	Judge        string     `gorm:"column:judge;primaryKey;size:32"`
	Verdict      string     `gorm:"column:verdict;size:32"`
	Note         string     `gorm:"column:note;type:longtext"`
	JudgedAt     *time.Time `gorm:"column:judged_at"`
}

func (workOrderAcceptanceResultRow) TableName() string { return "work_order_acceptance_results" }

// workOrderWatcherRow is one account or agent following a work order.
type workOrderWatcherRow struct {
	WorkOrderID string     `gorm:"column:work_order_id;primaryKey;size:64"`
	Watcher     string     `gorm:"column:watcher;primaryKey;size:128"`
	Created     *time.Time `gorm:"column:created_at"`
}

func (workOrderWatcherRow) TableName() string { return "work_order_watchers" }

// workflowTemplateProposalRow is one suggested template change and its full
// history (A3): the rule-engine verdict, the offline evaluation, the metric
// baseline, the status and any rollback. Immutable: decisions and rollbacks
// fill dedicated columns.
type workflowTemplateProposalRow struct {
	ID              string     `gorm:"column:id;primaryKey;size:64"`
	TemplateID      string     `gorm:"column:template_id;index:idx_workflow_template_proposals_template;size:128"`
	BaseVersion     int        `gorm:"column:base_version"`
	ProposedVersion int        `gorm:"column:proposed_version"`
	Instruction     string     `gorm:"column:instruction;type:longtext"`
	NewDefinition   []byte     `gorm:"column:new_definition;type:longtext"`
	Baseline        []byte     `gorm:"column:baseline;type:longtext"`
	Risk            []byte     `gorm:"column:risk;type:longtext"`
	Evaluation      []byte     `gorm:"column:evaluation;type:longtext"`
	Status          string     `gorm:"column:status;index:idx_workflow_template_proposals_status;size:32"`
	StatusReason    string     `gorm:"column:status_reason;size:64"`
	ProposedBy      string     `gorm:"column:proposed_by;size:128"`
	DecidedBy       string     `gorm:"column:decided_by;size:128"`
	DecisionNote    string     `gorm:"column:decision_note;type:longtext"`
	Rollback        []byte     `gorm:"column:rollback;type:longtext"`
	DecidedAt       *time.Time `gorm:"column:decided_at"`
	ObservedUntil   *time.Time `gorm:"column:observed_until"`
	Created         *time.Time `gorm:"column:created_at"`
}

func (workflowTemplateProposalRow) TableName() string { return "workflow_template_proposals" }

// projectRow is one project: the delivery unit a work order belongs to
// (A5). The id is chosen by the platform admin who opens the project and
// never changes; the name is the human-readable label.
type projectRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:128"`
	Name        string     `gorm:"column:name;size:255"`
	Description string     `gorm:"column:description;type:longtext"`
	Created     *time.Time `gorm:"column:created_at"`
	Updated     *time.Time `gorm:"column:updated_at"`
}

func (projectRow) TableName() string { return "projects" }

// issueRow is one entry of the requirement pool (plan D20, A5): what a
// client needs, written by a person, worked out through work orders. The
// version is the CAS guard of the human-driven state moves.
type issueRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	ProjectID   string     `gorm:"column:project_id;index:idx_issues_project;size:128"`
	Number      int        `gorm:"column:number"`
	Title       string     `gorm:"column:title;size:255"`
	Description string     `gorm:"column:description;type:longtext"`
	Status      string     `gorm:"column:status;size:32"`
	Assignee    string     `gorm:"column:assignee;size:128"`
	Version     int64      `gorm:"column:version"`
	Created     *time.Time `gorm:"column:created_at"`
	Updated     *time.Time `gorm:"column:updated_at"`
}

func (issueRow) TableName() string { return "issues" }

// issueCommentRow is one message in the discussion thread of an issue.
type issueCommentRow struct {
	ID         string     `gorm:"column:id;primaryKey;size:64"`
	IssueID    string     `gorm:"column:issue_id;index:idx_issue_comments_issue;size:64"`
	Author     string     `gorm:"column:author;size:128"`
	AuthorKind string     `gorm:"column:author_kind;size:32"`
	Body       string     `gorm:"column:body;type:longtext"`
	Created    *time.Time `gorm:"column:created_at"`
}

func (issueCommentRow) TableName() string { return "issue_comments" }

// issueEventRow is one line of the timeline of an issue: who moved it to
// which status, when.
type issueEventRow struct {
	ID      string     `gorm:"column:id;primaryKey;size:64"`
	IssueID string     `gorm:"column:issue_id;index:idx_issue_events_issue;size:64"`
	Type    string     `gorm:"column:type;size:32"`
	Actor   string     `gorm:"column:actor;size:128"`
	Detail  string     `gorm:"column:detail;type:longtext"`
	Created *time.Time `gorm:"column:created_at"`
}

func (issueEventRow) TableName() string { return "issue_events" }

// scheduleRuleRow holds a rule that generates work orders on a schedule.
type scheduleRuleRow struct {
	ID             string     `gorm:"column:id;primaryKey;size:64"`
	Name           string     `gorm:"column:name;size:255"`
	Cron           string     `gorm:"column:cron;size:128"`
	Enabled        bool       `gorm:"column:enabled"`
	ProjectID      string     `gorm:"column:project_id;size:128"`
	FlowTemplateID string     `gorm:"column:flow_template_id;size:128"`
	Title          string     `gorm:"column:title;size:255"`
	Requirement    string     `gorm:"column:requirement;type:longtext"`
	Acceptance     []byte     `gorm:"column:acceptance;type:longtext"`
	NextRun        *time.Time `gorm:"column:next_run;index:idx_schedule_rules_due"`
	Created        *time.Time `gorm:"column:created_at"`
	Updated        *time.Time `gorm:"column:updated_at"`
	// LastFired sits last: 009 adds it with an ALTER, and an added column
	// lands at the end of the table in both dialects.
	LastFired *time.Time `gorm:"column:last_fired_at"`
}

func (scheduleRuleRow) TableName() string { return "schedule_rules" }

type workOrderPreviewRow struct {
	ID              string     `gorm:"column:id;primaryKey;size:64"`
	WorkOrderID     string     `gorm:"column:work_order_id;uniqueIndex:uq_work_order_previews_order;size:64"`
	ProjectID       string     `gorm:"column:project_id;index:idx_work_order_previews_project,priority:1;size:128"`
	Kind            string     `gorm:"column:kind;size:32"`
	Status          string     `gorm:"column:status;index:idx_work_order_previews_status_expiry,priority:1;size:32"`
	SourcePath      string     `gorm:"column:source_path;size:1024"`
	StorageKey      string     `gorm:"column:storage_key;size:1024"`
	ContentSHA256   string     `gorm:"column:content_sha256;size:64"`
	CompressedSize  int64      `gorm:"column:compressed_size"`
	ExpandedSize    int64      `gorm:"column:expanded_size"`
	FileCount       int        `gorm:"column:file_count"`
	EntryFile       string     `gorm:"column:entry_file;size:512"`
	SPAFallback     bool       `gorm:"column:spa_fallback"`
	BackendURL      string     `gorm:"column:backend_url;size:1024"`
	ErrorText       string     `gorm:"column:error_text;type:longtext"`
	UploadTokenHash string     `gorm:"column:upload_token_hash;size:64"`
	UploadMaxBytes  int64      `gorm:"column:upload_max_bytes"`
	UploadExpiresAt *time.Time `gorm:"column:upload_expires_at"`
	LastAccessedAt  *time.Time `gorm:"column:last_accessed_at"`
	ExpiresAt       *time.Time `gorm:"column:expires_at;index:idx_work_order_previews_status_expiry,priority:2"`
	Created         *time.Time `gorm:"column:created_at;index:idx_work_order_previews_project,priority:2"`
	Updated         *time.Time `gorm:"column:updated_at"`
}

func (workOrderPreviewRow) TableName() string { return "work_order_previews" }

type previewSessionRow struct {
	ID             string     `gorm:"column:id;primaryKey;size:64"`
	PreviewID      string     `gorm:"column:preview_id;index:idx_preview_sessions_preview;size:64"`
	TokenHash      string     `gorm:"column:token_hash;uniqueIndex:uq_preview_sessions_hash;size:64"`
	BackendURL     string     `gorm:"column:backend_url;size:1024"`
	ExpiresAt      *time.Time `gorm:"column:expires_at"`
	Created        *time.Time `gorm:"column:created_at"`
	LastAccessedAt *time.Time `gorm:"column:last_accessed_at"`
	RevokedAt      *time.Time `gorm:"column:revoked_at"`
}

func (previewSessionRow) TableName() string { return "preview_sessions" }

type previewBlobRow struct {
	SHA256  string     `gorm:"column:sha256;primaryKey;size:64"`
	Content []byte     `gorm:"column:content;type:longblob"`
	Size    int64      `gorm:"column:size"`
	Created *time.Time `gorm:"column:created_at"`
}

func (previewBlobRow) TableName() string { return "preview_blobs" }

// notificationRow backs the @mention inbox (A-MENTIONS). The id is minted
// by the comment write path (prefix notif-), the recipient is an account
// login, and read_at is the only state the recipient flips.
type notificationRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	Recipient   string     `gorm:"column:recipient;size:128;index:idx_notifications_recipient"`
	WorkOrderID string     `gorm:"column:work_order_id;size:64"`
	CommentID   string     `gorm:"column:comment_id;size:64"`
	ReadAt      *time.Time `gorm:"column:read_at"`
	CreatedAt   time.Time  `gorm:"column:created_at"`
}

func (notificationRow) TableName() string { return "notifications" }

// allModels lists every table the store manages. autoMigrateIncremental adds
// whatever the running database is missing, so a new table only has to be
// listed here.
func allModels() []any {
	return []any{
		userRow{},
		localAccountRow{},
		apiTokenRow{},
		workOrderRow{},
		workOrderAcceptanceRow{},
		workOrderResourceRow{},
		workOrderOutputRow{},
		workOrderReviewRow{},
		workOrderNodeSnapshotRow{},
		workOrderCommentRow{},
		workOrderEventRow{},
		workOrderAcceptanceResultRow{},
		workOrderWatcherRow{},
		flowTemplateVersionRow{},
		workflowTemplateProposalRow{},
		resourceVersionRow{},
		projectRow{},
		issueRow{},
		issueCommentRow{},
		issueEventRow{},
		notificationRow{},
		scheduleRuleRow{},
		workOrderPreviewRow{},
		previewSessionRow{},
		previewBlobRow{},
	}
}
