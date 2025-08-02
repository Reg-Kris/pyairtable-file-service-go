package models

import "time"

// Request DTOs
type UploadFileRequest struct {
	TenantID    string            `json:"tenant_id" validate:"required"`
	UserID      string            `json:"user_id" validate:"required"`
	Filename    string            `json:"filename" validate:"required"`
	IsPublic    bool              `json:"is_public"`
	ExpiresAt   *time.Time        `json:"expires_at,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type GeneratePresignedURLRequest struct {
	TenantID     string            `json:"tenant_id" validate:"required"`
	UserID       string            `json:"user_id" validate:"required"`
	Filename     string            `json:"filename" validate:"required"`
	ContentType  string            `json:"content_type" validate:"required"`
	Size         int64             `json:"size" validate:"required,min=1"`
	IsPublic     bool              `json:"is_public"`
	ExpiresAt    *time.Time        `json:"expires_at,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

type ProcessFileRequest struct {
	JobType    ProcessingJobType     `json:"job_type" validate:"required"`
	Parameters map[string]interface{} `json:"parameters,omitempty"`
}

type ChunkedUploadInitRequest struct {
	TenantID     string            `json:"tenant_id" validate:"required"`
	UserID       string            `json:"user_id" validate:"required"`
	Filename     string            `json:"filename" validate:"required"`
	TotalSize    int64             `json:"total_size" validate:"required,min=1"`
	ChunkSize    int64             `json:"chunk_size" validate:"required,min=1"`
	ContentType  string            `json:"content_type" validate:"required"`
	IsPublic     bool              `json:"is_public"`
	ExpiresAt    *time.Time        `json:"expires_at,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

type ChunkedUploadCompleteRequest struct {
	SessionID string `json:"session_id" validate:"required"`
}

type ListFilesRequest struct {
	TenantID   string    `query:"tenant_id"`
	UserID     string    `query:"user_id"`
	MimeType   string    `query:"mime_type"`
	Status     string    `query:"status"`
	Tags       []string  `query:"tags"`
	CreatedAfter  *time.Time `query:"created_after"`
	CreatedBefore *time.Time `query:"created_before"`
	Page       int       `query:"page" validate:"min=1"`
	PageSize   int       `query:"page_size" validate:"min=1,max=100"`
	SortBy     string    `query:"sort_by"`
	SortOrder  string    `query:"sort_order"`
}

// Response DTOs
type FileResponse struct {
	ID               uint              `json:"id"`
	TenantID         string            `json:"tenant_id"`
	UserID           string            `json:"user_id"`
	Filename         string            `json:"filename"`
	OriginalName     string            `json:"original_name"`
	MimeType         string            `json:"mime_type"`
	Size             int64             `json:"size"`
	Hash             string            `json:"hash"`
	StorageType      StorageType       `json:"storage_type"`
	Status           FileStatus        `json:"status"`
	Metadata         map[string]string `json:"metadata"`
	Tags             []string          `json:"tags"`
	Width            *int              `json:"width,omitempty"`
	Height           *int              `json:"height,omitempty"`
	Duration         *int              `json:"duration,omitempty"`
	PageCount        *int              `json:"page_count,omitempty"`
	IsPublic         bool              `json:"is_public"`
	ExpiresAt        *time.Time        `json:"expires_at,omitempty"`
	DownloadCount    int64             `json:"download_count"`
	LastAccessedAt   *time.Time        `json:"last_accessed_at,omitempty"`
	VirusScanStatus  VirusScanStatus   `json:"virus_scan_status"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type PresignedURLResponse struct {
	UploadURL string            `json:"upload_url"`
	FileID    string            `json:"file_id"`
	ExpiresAt time.Time         `json:"expires_at"`
	Fields    map[string]string `json:"fields,omitempty"`
}

type ChunkedUploadInitResponse struct {
	SessionID    string    `json:"session_id"`
	ChunkSize    int64     `json:"chunk_size"`
	TotalChunks  int       `json:"total_chunks"`
	UploadURL    string    `json:"upload_url"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type ChunkedUploadStatusResponse struct {
	SessionID        string            `json:"session_id"`
	Status           SessionStatus     `json:"status"`
	TotalChunks      int               `json:"total_chunks"`
	UploadedChunks   map[string]bool   `json:"uploaded_chunks"`
	CompletedChunks  int               `json:"completed_chunks"`
	RemainingChunks  []int             `json:"remaining_chunks"`
	ExpiresAt        time.Time         `json:"expires_at"`
}

type ProcessingJobResponse struct {
	ID          uint                   `json:"id"`
	FileID      uint                   `json:"file_id"`
	JobType     ProcessingJobType      `json:"job_type"`
	Status      JobStatus              `json:"status"`
	Parameters  map[string]interface{} `json:"parameters"`
	ResultPath  string                 `json:"result_path,omitempty"`
	ErrorMsg    string                 `json:"error_msg,omitempty"`
	StartedAt   *time.Time             `json:"started_at,omitempty"`
	CompletedAt *time.Time             `json:"completed_at,omitempty"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

type FileListResponse struct {
	Files      []FileResponse `json:"files"`
	Total      int64          `json:"total"`
	Page       int            `json:"page"`
	PageSize   int            `json:"page_size"`
	TotalPages int            `json:"total_pages"`
}

type DownloadURLResponse struct {
	DownloadURL string    `json:"download_url"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type TenantQuotaResponse struct {
	TenantID       string `json:"tenant_id"`
	StorageLimit   int64  `json:"storage_limit"`
	StorageUsed    int64  `json:"storage_used"`
	StoragePercent float64 `json:"storage_percent"`
	FileCountLimit int    `json:"file_count_limit"`
	FileCountUsed  int    `json:"file_count_used"`
	FileCountPercent float64 `json:"file_count_percent"`
}

type FileStatsResponse struct {
	TotalFiles      int64                    `json:"total_files"`
	TotalSize       int64                    `json:"total_size"`
	FilesByType     map[string]int64         `json:"files_by_type"`
	FilesByStatus   map[FileStatus]int64     `json:"files_by_status"`
	SizeByType      map[string]int64         `json:"size_by_type"`
	UploadTrends    []DailyUploadStats       `json:"upload_trends"`
}

type DailyUploadStats struct {
	Date      time.Time `json:"date"`
	FileCount int64     `json:"file_count"`
	TotalSize int64     `json:"total_size"`
}

// Error responses
type ErrorResponse struct {
	Error   string                 `json:"error"`
	Code    string                 `json:"code,omitempty"`
	Details map[string]interface{} `json:"details,omitempty"`
}

type ValidationErrorResponse struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields"`
}