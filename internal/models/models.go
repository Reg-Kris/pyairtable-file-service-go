package models

import (
	"time"

	"gorm.io/gorm"
)

// BaseModel contains common fields for all models
type BaseModel struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// File represents a file stored in the system
type File struct {
	BaseModel
	TenantID     string            `gorm:"size:36;not null;index" json:"tenant_id"`
	UserID       string            `gorm:"size:36;not null;index" json:"user_id"`
	Filename     string            `gorm:"size:255;not null" json:"filename"`
	OriginalName string            `gorm:"size:255;not null" json:"original_name"`
	MimeType     string            `gorm:"size:100;not null" json:"mime_type"`
	Size         int64             `gorm:"not null" json:"size"`
	Hash         string            `gorm:"size:64;not null;unique_index" json:"hash"`
	StoragePath  string            `gorm:"size:500;not null" json:"storage_path"`
	StorageType  StorageType       `gorm:"type:varchar(20);not null;default:'local'" json:"storage_type"`
	Status       FileStatus        `gorm:"type:varchar(20);not null;default:'uploaded'" json:"status"`
	Metadata     map[string]string `gorm:"type:jsonb" json:"metadata"`
	Tags         []FileTag         `json:"tags,omitempty"`
	ProcessingJobs []ProcessingJob `json:"processing_jobs,omitempty"`
	AccessLogs   []FileAccessLog   `json:"access_logs,omitempty"`
	
	// File type specific fields
	Width     *int    `json:"width,omitempty"`      // For images
	Height    *int    `json:"height,omitempty"`     // For images
	Duration  *int    `json:"duration,omitempty"`   // For audio/video
	PageCount *int    `json:"page_count,omitempty"` // For documents
	
	// Security and access
	IsPublic        bool      `gorm:"default:false" json:"is_public"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	DownloadCount   int64     `gorm:"default:0" json:"download_count"`
	LastAccessedAt  *time.Time `json:"last_accessed_at,omitempty"`
	
	// Virus scanning
	VirusScanStatus VirusScanStatus `gorm:"type:varchar(20);default:'pending'" json:"virus_scan_status"`
	VirusScanResult string          `gorm:"type:text" json:"virus_scan_result,omitempty"`
}

// FileTag represents tags associated with files
type FileTag struct {
	BaseModel
	FileID uint   `gorm:"not null;index" json:"file_id"`
	Tag    string `gorm:"size:100;not null" json:"tag"`
	File   File   `gorm:"foreignKey:FileID" json:"-"`
}

// ProcessingJob represents background processing jobs for files
type ProcessingJob struct {
	BaseModel
	FileID      uint              `gorm:"not null;index" json:"file_id"`
	JobType     ProcessingJobType `gorm:"type:varchar(50);not null" json:"job_type"`
	Status      JobStatus         `gorm:"type:varchar(20);not null;default:'pending'" json:"status"`
	Parameters  map[string]interface{} `gorm:"type:jsonb" json:"parameters"`  
	ResultPath  string            `gorm:"size:500" json:"result_path,omitempty"`
	ErrorMsg    string            `gorm:"type:text" json:"error_msg,omitempty"`
	StartedAt   *time.Time        `json:"started_at,omitempty"`
	CompletedAt *time.Time        `json:"completed_at,omitempty"`
	File        File              `gorm:"foreignKey:FileID" json:"-"`
}

// FileAccessLog tracks file access for audit purposes
type FileAccessLog struct {
	BaseModel
	FileID    uint       `gorm:"not null;index" json:"file_id"`
	UserID    string     `gorm:"size:36;not null;index" json:"user_id"`
	Action    string     `gorm:"size:50;not null" json:"action"` // download, view, upload, delete
	IPAddress string     `gorm:"size:45" json:"ip_address"`
	UserAgent string     `gorm:"size:500" json:"user_agent"`
	File      File       `gorm:"foreignKey:FileID" json:"-"`
}

// TenantQuota tracks storage quotas per tenant
type TenantQuota struct {
	BaseModel
	TenantID      string `gorm:"size:36;not null;unique" json:"tenant_id"`
	StorageLimit  int64  `gorm:"not null" json:"storage_limit"`  // in bytes
	StorageUsed   int64  `gorm:"default:0" json:"storage_used"`  // in bytes
	FileCountLimit int   `gorm:"not null" json:"file_count_limit"`
	FileCountUsed  int   `gorm:"default:0" json:"file_count_used"`
}

// UploadSession represents multipart/chunked upload sessions
type UploadSession struct {
	BaseModel
	SessionID    string            `gorm:"size:36;not null;unique" json:"session_id"`
	TenantID     string            `gorm:"size:36;not null;index" json:"tenant_id"`
	UserID       string            `gorm:"size:36;not null;index" json:"user_id"`
	Filename     string            `gorm:"size:255;not null" json:"filename"`
	TotalSize    int64             `gorm:"not null" json:"total_size"`
	ChunkSize    int64             `gorm:"not null" json:"chunk_size"`
	TotalChunks  int               `gorm:"not null" json:"total_chunks"`
	UploadedChunks map[string]bool `gorm:"type:jsonb" json:"uploaded_chunks"`
	Status       SessionStatus     `gorm:"type:varchar(20);not null;default:'active'" json:"status"`
	ExpiresAt    time.Time         `gorm:"not null" json:"expires_at"`
	Metadata     map[string]string `gorm:"type:jsonb" json:"metadata"`
}

// Enums
type StorageType string
const (
	StorageTypeLocal StorageType = "local"
	StorageTypeS3    StorageType = "s3"
	StorageTypeGCS   StorageType = "gcs"
)

type FileStatus string
const (
	FileStatusUploaded   FileStatus = "uploaded"
	FileStatusProcessing FileStatus = "processing"
	FileStatusReady      FileStatus = "ready"
	FileStatusError      FileStatus = "error"
	FileStatusDeleted    FileStatus = "deleted"
)

type VirusScanStatus string
const (
	VirusScanStatusPending VirusScanStatus = "pending"
	VirusScanStatusClean   VirusScanStatus = "clean"
	VirusScanStatusThreat  VirusScanStatus = "threat"
	VirusScanStatusError   VirusScanStatus = "error"
)

type ProcessingJobType string
const (
	JobTypeImageResize     ProcessingJobType = "image_resize"
	JobTypeImageCrop       ProcessingJobType = "image_crop"
	JobTypeImageConvert    ProcessingJobType = "image_convert"
	JobTypeThumbnail       ProcessingJobType = "thumbnail"
	JobTypePDFPreview      ProcessingJobType = "pdf_preview"
	JobTypeVideoTranscode  ProcessingJobType = "video_transcode"
	JobTypeVirusScan       ProcessingJobType = "virus_scan"
	JobTypeMetadataExtract ProcessingJobType = "metadata_extract"
)

type JobStatus string
const (
	JobStatusPending    JobStatus = "pending"
	JobStatusRunning    JobStatus = "running"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
	JobStatusCancelled  JobStatus = "cancelled"
)

type SessionStatus string
const (
	SessionStatusActive    SessionStatus = "active"
	SessionStatusCompleted SessionStatus = "completed"
	SessionStatusExpired   SessionStatus = "expired"
	SessionStatusCancelled SessionStatus = "cancelled"
)

// TableName methods
func (File) TableName() string { return "files" }
func (FileTag) TableName() string { return "file_tags" }
func (ProcessingJob) TableName() string { return "processing_jobs" }
func (FileAccessLog) TableName() string { return "file_access_logs" }
func (TenantQuota) TableName() string { return "tenant_quotas" }
func (UploadSession) TableName() string { return "upload_sessions" }