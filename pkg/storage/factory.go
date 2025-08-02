package storage

import (
	"context"
	"fmt"
)

// NewStorageProvider creates a new storage provider based on configuration
func NewStorageProvider(ctx context.Context, config Config) (StorageProvider, error) {
	switch config.Provider {
	case "local":
		return NewLocalStorage(config.Local)
		
	case "s3":
		return NewS3Storage(ctx, config.S3)
		
	case "gcs":
		return NewGCSStorage(ctx, config.GCS)
		
	default:
		return nil, fmt.Errorf("unsupported storage provider: %s", config.Provider)
	}
}

// NewChunkedUploader creates a chunked uploader for the given storage provider
func NewChunkedUploader(provider StorageProvider, path string) (ChunkedUploader, error) {
	switch p := provider.(type) {
	case *S3Storage:
		return p.NewChunkedUploader(path), nil
		
	case *GCSStorage:
		return p.NewChunkedUploader(path), nil
		
	case *LocalStorage:
		// Local storage doesn't support chunked uploads in this implementation
		return nil, fmt.Errorf("chunked uploads not supported for local storage")
		
	default:
		return nil, fmt.Errorf("chunked uploads not supported for this storage provider")
	}
}