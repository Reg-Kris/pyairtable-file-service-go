package storage

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"
)

// GCSStorage implements StorageProvider for Google Cloud Storage
type GCSStorage struct {
	client *storage.Client
	bucket string
}

// NewGCSStorage creates a new GCS storage provider
func NewGCSStorage(ctx context.Context, cfg GCSConfig) (*GCSStorage, error) {
	var opts []option.ClientOption
	
	if cfg.CredentialsFile != "" {
		opts = append(opts, option.WithCredentialsFile(cfg.CredentialsFile))
	} else if cfg.CredentialsJSON != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(cfg.CredentialsJSON)))
	}
	
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCS client: %w", err)
	}
	
	return &GCSStorage{
		client: client,
		bucket: cfg.Bucket,
	}, nil
}

// Upload uploads a file to GCS
func (gcs *GCSStorage) Upload(ctx context.Context, path string, reader io.Reader, metadata map[string]string) error {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	writer := obj.NewWriter(ctx)
	
	defer writer.Close()
	
	// Set metadata
	if len(metadata) > 0 {
		writer.Metadata = metadata
		
		// Set content type if provided
		if contentType, exists := metadata["content-type"]; exists {
			writer.ContentType = contentType
		}
	}
	
	if _, err := io.Copy(writer, reader); err != nil {
		return fmt.Errorf("failed to upload to GCS: %w", err)
	}
	
	return nil
}

// Download downloads a file from GCS
func (gcs *GCSStorage) Download(ctx context.Context, path string) (io.ReadCloser, error) {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	reader, err := obj.NewReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to download from GCS: %w", err)
	}
	
	return reader, nil
}

// Delete deletes a file from GCS
func (gcs *GCSStorage) Delete(ctx context.Context, path string) error {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	
	if err := obj.Delete(ctx); err != nil {
		return fmt.Errorf("failed to delete from GCS: %w", err)
	}
	
	return nil
}

// Exists checks if a file exists in GCS
func (gcs *GCSStorage) Exists(ctx context.Context, path string) (bool, error) {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	
	_, err := obj.Attrs(ctx)
	if err != nil {
		if err == storage.ErrObjectNotExist {
			return false, nil
		}
		return false, fmt.Errorf("failed to check object existence: %w", err)
	}
	
	return true, nil
}

// GetSize returns the size of a file in GCS
func (gcs *GCSStorage) GetSize(ctx context.Context, path string) (int64, error) {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	
	attrs, err := obj.Attrs(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get object attributes: %w", err)
	}
	
	return attrs.Size, nil
}

// GetMetadata returns metadata for a file in GCS
func (gcs *GCSStorage) GetMetadata(ctx context.Context, path string) (map[string]string, error) {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	
	attrs, err := obj.Attrs(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get object attributes: %w", err)
	}
	
	metadata := make(map[string]string)
	
	// Copy user metadata
	for key, value := range attrs.Metadata {
		metadata[key] = value
	}
	
	// Add system metadata
	metadata["content-type"] = attrs.ContentType
	metadata["etag"] = attrs.Etag
	metadata["last-modified"] = attrs.Updated.Format(time.RFC3339)
	
	return metadata, nil
}

// GeneratePresignedURL generates a presigned URL for GCS
func (gcs *GCSStorage) GeneratePresignedURL(ctx context.Context, path string, operation string, expiry time.Duration) (string, error) {
	obj := gcs.client.Bucket(gcs.bucket).Object(path)
	
	var method string
	switch operation {
	case "GET", "download":
		method = "GET"
	case "PUT", "upload":
		method = "PUT"
	default:
		return "", fmt.Errorf("unsupported operation: %s", operation)
	}
	
	opts := &storage.SignedURLOptions{
		Scheme:  storage.SigningSchemeV4,
		Method:  method,
		Expires: time.Now().Add(expiry),
	}
	
	url, err := obj.SignedURL(opts)
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}
	
	return url, nil
}

// ListFiles lists files in GCS with a given prefix
func (gcs *GCSStorage) ListFiles(ctx context.Context, prefix string) ([]FileInfo, error) {
	bucket := gcs.client.Bucket(gcs.bucket)
	query := &storage.Query{Prefix: prefix}
	
	var files []FileInfo
	it := bucket.Objects(ctx, query)
	
	for {
		attrs, err := it.Next()
		if err != nil {
			if err == storage.ErrObjectNotExist {
				break
			}
			return nil, fmt.Errorf("failed to list objects: %w", err)
		}
		
		// Convert GCS metadata to our format
		metadata := make(map[string]string)
		for key, value := range attrs.Metadata {
			metadata[key] = value
		}
		metadata["content-type"] = attrs.ContentType
		
		files = append(files, FileInfo{
			Path:         attrs.Name,
			Size:         attrs.Size,
			LastModified: attrs.Updated,
			ETag:         attrs.Etag,
			ContentType:  attrs.ContentType,
			Metadata:     metadata,
		})
	}
	
	return files, nil
}

// Copy copies a file within GCS
func (gcs *GCSStorage) Copy(ctx context.Context, srcPath, dstPath string) error {
	src := gcs.client.Bucket(gcs.bucket).Object(srcPath)
	dst := gcs.client.Bucket(gcs.bucket).Object(dstPath)
	
	_, err := dst.CopierFrom(src).Run(ctx)
	if err != nil {
		return fmt.Errorf("failed to copy object in GCS: %w", err)
	}
	
	return nil
}

// Move moves a file within GCS (copy then delete)
func (gcs *GCSStorage) Move(ctx context.Context, srcPath, dstPath string) error {
	// Copy the object
	if err := gcs.Copy(ctx, srcPath, dstPath); err != nil {
		return err
	}
	
	// Delete the original
	if err := gcs.Delete(ctx, srcPath); err != nil {
		// Try to delete the copied object to maintain consistency
		gcs.Delete(ctx, dstPath)
		return fmt.Errorf("failed to delete source object after copy: %w", err)
	}
	
	return nil
}

// GCSChunkedUploader implements ChunkedUploader for GCS resumable uploads
type GCSChunkedUploader struct {
	storage *GCSStorage
	path    string
}

// NewGCSChunkedUploader creates a new chunked uploader for GCS
func (gcs *GCSStorage) NewChunkedUploader(path string) *GCSChunkedUploader {
	return &GCSChunkedUploader{
		storage: gcs,
		path:    path,
	}
}

// InitiateMultipartUpload starts a resumable upload in GCS
func (gcu *GCSChunkedUploader) InitiateMultipartUpload(ctx context.Context, path string, options UploadOptions) (string, error) {
	obj := gcu.storage.client.Bucket(gcu.storage.bucket).Object(path)
	writer := obj.NewWriter(ctx)
	
	// Set options
	if options.ContentType != "" {
		writer.ContentType = options.ContentType
	}
	
	if len(options.Metadata) > 0 {
		writer.Metadata = options.Metadata
	}
	
	// For GCS, we return a session identifier
	// In a real implementation, you'd store writer state somewhere
	sessionID := fmt.Sprintf("gcs-%s-%d", path, time.Now().UnixNano())
	
	return sessionID, nil
}

// UploadPart uploads a single part of a resumable upload
func (gcu *GCSChunkedUploader) UploadPart(ctx context.Context, uploadID string, partNumber int, reader io.Reader) (string, error) {
	// GCS handles resumable uploads differently than S3
	// This is a simplified implementation
	// In practice, you'd use the resumable upload protocol
	
	// For now, we'll simulate by reading the data and storing part info
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("failed to read part data: %w", err)
	}
	
	// Generate an ETag-like identifier
	etag := fmt.Sprintf("part-%d-%d", partNumber, len(data))
	
	return etag, nil
}

// CompleteMultipartUpload completes a resumable upload
func (gcu *GCSChunkedUploader) CompleteMultipartUpload(ctx context.Context, uploadID string, parts []CompletedPart) error {
	// In a real implementation, you'd finalize the resumable upload
	// For now, we'll just validate that all parts are present
	
	if len(parts) == 0 {
		return fmt.Errorf("no parts to complete")
	}
	
	return nil
}

// AbortMultipartUpload aborts a resumable upload
func (gcu *GCSChunkedUploader) AbortMultipartUpload(ctx context.Context, uploadID string) error {
	// In a real implementation, you'd cancel the resumable upload session
	return nil
}

// ListParts lists uploaded parts of a resumable upload
func (gcu *GCSChunkedUploader) ListParts(ctx context.Context, uploadID string) ([]PartInfo, error) {
	// In a real implementation, you'd query the resumable upload status
	// For now, return empty list
	return []PartInfo{}, nil
}