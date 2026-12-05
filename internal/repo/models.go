package repo

import "time"

// gorm row models. They describe the physical tables: the columns that are
// filtered on or compared are real columns, everything else lives in a JSON
// payload column.
//
// Time fields are deliberately named Created/Updated (not CreatedAt/UpdatedAt)
// so gorm never auto-fills them; every writer sets them explicitly.

type userRow struct {
	ID           int64      `gorm:"column:id;primaryKey;autoIncrement"`
	StaffID      int        `gorm:"column:staff_id"`
	LoginName    string     `gorm:"column:login_name;uniqueIndex:uq_users_login;size:64"`
	ChineseName  string     `gorm:"column:chinese_name;size:128"`
	DeptID       int        `gorm:"column:dept_id"`
	DeptName     string     `gorm:"column:dept_name;size:128"`
	PlatformRole string     `gorm:"column:platform_role;size:32"`
	DisabledAt   *time.Time `gorm:"column:disabled_at"`
	DisabledBy   string     `gorm:"column:disabled_by;size:64;not null;default:''"`
	Created      *time.Time `gorm:"column:created_at"`
	Updated      *time.Time `gorm:"column:updated_at"`
}

func (userRow) TableName() string { return "users" }

type apiTokenRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	UserID      int64      `gorm:"column:user_id;index:idx_api_tokens_user"`
	Name        string     `gorm:"column:name;size:128"`
	Prefix      string     `gorm:"column:prefix;size:24"`
	TokenHash   string     `gorm:"column:token_hash;uniqueIndex:uq_api_tokens_hash;size:64"`
	SealedToken string     `gorm:"column:sealed_token;type:text"`
	LastUsedAt  *time.Time `gorm:"column:last_used_at"`
	ExpiresAt   *time.Time `gorm:"column:expires_at"`
	Created     time.Time  `gorm:"column:created_at"`
	RevokedAt   *time.Time `gorm:"column:revoked_at"`
}

func (apiTokenRow) TableName() string { return "api_tokens" }

type workOrderRow struct {
	ID             string     `gorm:"column:id;primaryKey;size:64"`
	ProjectID      string     `gorm:"column:project_id;index:idx_work_orders_project;size:64"`
	Number         int        `gorm:"column:number;index:idx_work_orders_number"`
	Title          string     `gorm:"column:title;size:255"`
	Status         string     `gorm:"column:status;index:idx_work_orders_status;size:32"`
	FlowTemplateID string     `gorm:"column:flow_template_id;index:idx_work_orders_template;size:64"`
	ClaimedBy      string     `gorm:"column:claimed_by;index:idx_work_orders_claimed_by;size:64"`
	Version        int64      `gorm:"column:version"`
	Payload        []byte     `gorm:"column:payload;type:json"`
	Created        *time.Time `gorm:"column:created_at;index:idx_work_orders_project,priority:2"`
	Updated        *time.Time `gorm:"column:updated_at"`
}

func (workOrderRow) TableName() string { return "work_orders" }

type workOrderPreviewRow struct {
	ID              string     `gorm:"column:id;primaryKey;size:64"`
	WorkOrderID     string     `gorm:"column:work_order_id;uniqueIndex:uq_work_order_previews_order;size:64"`
	ProjectID       string     `gorm:"column:project_id;index:idx_work_order_previews_project;size:64"`
	Kind            string     `gorm:"column:kind;size:32"`
	Status          string     `gorm:"column:status;index:idx_work_order_previews_status_expiry;size:32"`
	SourcePath      string     `gorm:"column:source_path;size:1024"`
	StorageKey      string     `gorm:"column:storage_key;size:1024"`
	ContentSHA256   string     `gorm:"column:content_sha256;size:64"`
	CompressedSize  int64      `gorm:"column:compressed_size"`
	ExpandedSize    int64      `gorm:"column:expanded_size"`
	FileCount       int        `gorm:"column:file_count"`
	EntryFile       string     `gorm:"column:entry_file;size:512"`
	SPAFallback     bool       `gorm:"column:spa_fallback"`
	BackendURL      string     `gorm:"column:backend_url;size:1024"`
	ErrorText       string     `gorm:"column:error_text;type:text"`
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

// allModels lists every table the store manages. autoMigrateIncremental adds
// whatever the running database is missing, so a new table only has to be
// listed here.
func allModels() []any {
	return []any{
		userRow{},
		apiTokenRow{},
		workOrderRow{},
		workOrderPreviewRow{},
		previewSessionRow{},
		previewBlobRow{},
	}
}
