package storage

import (
	"context"
	"io"
	"time"
)

// StorageProvider defines the interface for file storage backends
type StorageProvider interface {
	// Upload uploads a file to storage
	Upload(ctx context.Context, path string, reader io.Reader, metadata map[string]string) error
	
	// Download downloads a file from storage
	Download(ctx context.Context, path string) (io.ReadCloser, error)
	
	// Delete deletes a file from storage
	Delete(ctx context.Context, path string) error
	
	// Exists checks if a file exists in storage
	Exists(ctx context.Context, path string) (bool, error)
	
	// GetSize returns the size of a file in storage
	GetSize(ctx context.Context, path string) (int64, error)
	
	// GetMetadata returns metadata for a file
	GetMetadata(ctx context.Context, path string) (map[string]string, error)
	
	// GeneratePresignedURL generates a presigned URL for direct upload/download
	GeneratePresignedURL(ctx context.Context, path string, operation string, expiry time.Duration) (string, error)
	
	// ListFiles lists files in a directory
	ListFiles(ctx context.Context, prefix string) ([]FileInfo, error)
	
	// Copy copies a file within storage
	Copy(ctx context.Context, srcPath, dstPath string) error
	
	// Move moves a file within storage
	Move(ctx context.Context, srcPath, dstPath string) error
}

// FileInfo represents information about a stored file
type FileInfo struct {
	Path         string
	Size         int64
	LastModified time.Time
	ETag         string
	ContentType  string
	Metadata     map[string]string
}

// UploadOptions contains options for file upload
type UploadOptions struct {
	ContentType     string
	ContentEncoding string
	CacheControl    string
	Metadata        map[string]string
	Public          bool
	ServerSideEncryption bool
}

// ChunkedUploader defines interface for chunked/multipart uploads
type ChunkedUploader interface {
	// InitiateMultipartUpload starts a multipart upload
	InitiateMultipartUpload(ctx context.Context, path string, options UploadOptions) (string, error)
	
	// UploadPart uploads a single part of a multipart upload
	UploadPart(ctx context.Context, uploadID string, partNumber int, reader io.Reader) (string, error)
	
	// CompleteMultipartUpload completes a multipart upload
	CompleteMultipartUpload(ctx context.Context, uploadID string, parts []CompletedPart) error
	
	// AbortMultipartUpload aborts a multipart upload
	AbortMultipartUpload(ctx context.Context, uploadID string) error
	
	// ListParts lists uploaded parts of a multipart upload
	ListParts(ctx context.Context, uploadID string) ([]PartInfo, error)
}

// CompletedPart represents a completed part of a multipart upload
type CompletedPart struct {
	PartNumber int
	ETag       string
}

// PartInfo represents information about an uploaded part
type PartInfo struct {
	PartNumber   int
	Size         int64
	ETag         string
	LastModified time.Time
}

// Configuration for different storage providers
type Config struct {
	Provider string `mapstructure:"provider"`
	Local    LocalConfig `mapstructure:"local"`
	S3       S3Config `mapstructure:"s3"`
	GCS      GCSConfig `mapstructure:"gcs"`
}

type LocalConfig struct {
	BasePath    string `mapstructure:"base_path"`
	TempPath    string `mapstructure:"temp_path"`
	Permissions string `mapstructure:"permissions"`
}

type S3Config struct {
	Region          string `mapstructure:"region"`
	Bucket          string `mapstructure:"bucket"`
	AccessKeyID     string `mapstructure:"access_key_id"`
	SecretAccessKey string `mapstructure:"secret_access_key"`
	Endpoint        string `mapstructure:"endpoint"`
	UseSSL          bool   `mapstructure:"use_ssl"`
	PathStyle       bool   `mapstructure:"path_style"`
}

type GCSConfig struct {
	ProjectID           string `mapstructure:"project_id"`
	Bucket              string `mapstructure:"bucket"`
	CredentialsFile     string `mapstructure:"credentials_file"`
	CredentialsJSON     string `mapstructure:"credentials_json"`
}