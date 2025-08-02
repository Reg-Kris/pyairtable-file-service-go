package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3Storage implements StorageProvider for Amazon S3
type S3Storage struct {
	client *s3.Client
	bucket string
}

// NewS3Storage creates a new S3 storage provider
func NewS3Storage(ctx context.Context, cfg S3Config) (*S3Storage, error) {
	var awsCfg aws.Config
	var err error
	
	if cfg.AccessKeyID != "" && cfg.SecretAccessKey != "" {
		// Use provided credentials
		awsCfg, err = config.LoadDefaultConfig(ctx,
			config.WithRegion(cfg.Region),
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
				cfg.AccessKeyID,
				cfg.SecretAccessKey,
				"",
			)),
		)
	} else {
		// Use default credential chain (IAM role, environment variables, etc.)
		awsCfg, err = config.LoadDefaultConfig(ctx, config.WithRegion(cfg.Region))
	}
	
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}
	
	// Create S3 client with custom endpoint if provided
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		if cfg.PathStyle {
			o.UsePathStyle = true
		}
	})
	
	return &S3Storage{
		client: client,
		bucket: cfg.Bucket,
	}, nil
}

// Upload uploads a file to S3
func (s3s *S3Storage) Upload(ctx context.Context, path string, reader io.Reader, metadata map[string]string) error {
	input := &s3.PutObjectInput{
		Bucket: aws.String(s3s.bucket),
		Key:    aws.String(path),
		Body:   reader,
	}
	
	// Add metadata
	if len(metadata) > 0 {
		input.Metadata = metadata
		
		// Set content type if provided
		if contentType, exists := metadata["content-type"]; exists {
			input.ContentType = aws.String(contentType)
		}
	}
	
	_, err := s3s.client.PutObject(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to upload to S3: %w", err)
	}
	
	return nil
}

// Download downloads a file from S3
func (s3s *S3Storage) Download(ctx context.Context, path string) (io.ReadCloser, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(s3s.bucket),
		Key:    aws.String(path),
	}
	
	result, err := s3s.client.GetObject(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to download from S3: %w", err)
	}
	
	return result.Body, nil
}

// Delete deletes a file from S3
func (s3s *S3Storage) Delete(ctx context.Context, path string) error {
	input := &s3.DeleteObjectInput{
		Bucket: aws.String(s3s.bucket),
		Key:    aws.String(path),
	}
	
	_, err := s3s.client.DeleteObject(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to delete from S3: %w", err)
	}
	
	return nil
}

// Exists checks if a file exists in S3
func (s3s *S3Storage) Exists(ctx context.Context, path string) (bool, error) {
	input := &s3.HeadObjectInput{
		Bucket: aws.String(s3s.bucket),
		Key:    aws.String(path),
	}
	
	_, err := s3s.client.HeadObject(ctx, input)
	if err != nil {
		var nsk *types.NoSuchKey
		if errors.As(err, &nsk) {
			return false, nil
		}
		return false, fmt.Errorf("failed to check object existence: %w", err)
	}
	
	return true, nil
}

// GetSize returns the size of a file in S3
func (s3s *S3Storage) GetSize(ctx context.Context, path string) (int64, error) {
	input := &s3.HeadObjectInput{
		Bucket: aws.String(s3s.bucket),
		Key:    aws.String(path),
	}
	
	result, err := s3s.client.HeadObject(ctx, input)
	if err != nil {
		return 0, fmt.Errorf("failed to get object metadata: %w", err)
	}
	
	return *result.ContentLength, nil
}

// GetMetadata returns metadata for a file in S3
func (s3s *S3Storage) GetMetadata(ctx context.Context, path string) (map[string]string, error) {
	input := &s3.HeadObjectInput{
		Bucket: aws.String(s3s.bucket),
		Key:    aws.String(path),
	}
	
	result, err := s3s.client.HeadObject(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to get object metadata: %w", err)
	}
	
	metadata := make(map[string]string)
	
	// Copy user metadata
	for key, value := range result.Metadata {
		metadata[key] = value
	}
	
	// Add system metadata
	if result.ContentType != nil {
		metadata["content-type"] = *result.ContentType
	}
	if result.ETag != nil {
		metadata["etag"] = *result.ETag
	}
	if result.LastModified != nil {
		metadata["last-modified"] = result.LastModified.Format(time.RFC3339)
	}
	
	return metadata, nil
}

// GeneratePresignedURL generates a presigned URL for S3
func (s3s *S3Storage) GeneratePresignedURL(ctx context.Context, path string, operation string, expiry time.Duration) (string, error) {
	presignClient := s3.NewPresignClient(s3s.client)
	
	switch operation {
	case "GET", "download":
		request, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
			Bucket: aws.String(s3s.bucket),
			Key:    aws.String(path),
		}, func(opts *s3.PresignOptions) {
			opts.Expires = expiry
		})
		if err != nil {
			return "", fmt.Errorf("failed to generate presigned GET URL: %w", err)
		}
		return request.URL, nil
		
	case "PUT", "upload":
		request, err := presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(s3s.bucket),
			Key:    aws.String(path),
		}, func(opts *s3.PresignOptions) {
			opts.Expires = expiry
		})
		if err != nil {
			return "", fmt.Errorf("failed to generate presigned PUT URL: %w", err)
		}
		return request.URL, nil
		
	default:
		return "", fmt.Errorf("unsupported operation: %s", operation)
	}
}

// ListFiles lists files in S3 with a given prefix
func (s3s *S3Storage) ListFiles(ctx context.Context, prefix string) ([]FileInfo, error) {
	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(s3s.bucket),
		Prefix: aws.String(prefix),
	}
	
	var files []FileInfo
	paginator := s3.NewListObjectsV2Paginator(s3s.client, input)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list objects: %w", err)
		}
		
		for _, obj := range page.Contents {
			// Get metadata for each object (this is expensive, might want to optimize)
			metadata, _ := s3s.GetMetadata(ctx, *obj.Key)
			
			files = append(files, FileInfo{
				Path:         *obj.Key,
				Size:         *obj.Size,
				LastModified: *obj.LastModified,
				ETag:         strings.Trim(*obj.ETag, "\""),
				ContentType:  metadata["content-type"],
				Metadata:     metadata,
			})
		}
	}
	
	return files, nil
}

// Copy copies a file within S3
func (s3s *S3Storage) Copy(ctx context.Context, srcPath, dstPath string) error {
	copySource := fmt.Sprintf("%s/%s", s3s.bucket, srcPath)
	
	input := &s3.CopyObjectInput{
		Bucket:     aws.String(s3s.bucket),
		Key:        aws.String(dstPath),
		CopySource: aws.String(copySource),
	}
	
	_, err := s3s.client.CopyObject(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to copy object in S3: %w", err)
	}
	
	return nil
}

// Move moves a file within S3 (copy then delete)
func (s3s *S3Storage) Move(ctx context.Context, srcPath, dstPath string) error {
	// Copy the object
	if err := s3s.Copy(ctx, srcPath, dstPath); err != nil {
		return err
	}
	
	// Delete the original
	if err := s3s.Delete(ctx, srcPath); err != nil {
		// Try to delete the copied object to maintain consistency
		s3s.Delete(ctx, dstPath)
		return fmt.Errorf("failed to delete source object after copy: %w", err)
	}
	
	return nil
}

// S3ChunkedUploader implements ChunkedUploader for S3 multipart uploads
type S3ChunkedUploader struct {
	storage *S3Storage
	path    string
}

// NewS3ChunkedUploader creates a new chunked uploader for S3
func (s3s *S3Storage) NewChunkedUploader(path string) *S3ChunkedUploader {
	return &S3ChunkedUploader{
		storage: s3s,
		path:    path,
	}
}

// InitiateMultipartUpload starts a multipart upload in S3
func (scu *S3ChunkedUploader) InitiateMultipartUpload(ctx context.Context, path string, options UploadOptions) (string, error) {
	input := &s3.CreateMultipartUploadInput{
		Bucket: aws.String(scu.storage.bucket),
		Key:    aws.String(path),
	}
	
	if options.ContentType != "" {
		input.ContentType = aws.String(options.ContentType)
	}
	
	if len(options.Metadata) > 0 {
		input.Metadata = options.Metadata
	}
	
	result, err := scu.storage.client.CreateMultipartUpload(ctx, input)
	if err != nil {
		return "", fmt.Errorf("failed to initiate multipart upload: %w", err)
	}
	
	return *result.UploadId, nil
}

// UploadPart uploads a single part of a multipart upload
func (scu *S3ChunkedUploader) UploadPart(ctx context.Context, uploadID string, partNumber int, reader io.Reader) (string, error) {
	input := &s3.UploadPartInput{
		Bucket:     aws.String(scu.storage.bucket),
		Key:        aws.String(scu.path),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(int32(partNumber)),
		Body:       reader,
	}
	
	result, err := scu.storage.client.UploadPart(ctx, input)
	if err != nil {
		return "", fmt.Errorf("failed to upload part %d: %w", partNumber, err)
	}
	
	return *result.ETag, nil
}

// CompleteMultipartUpload completes a multipart upload
func (scu *S3ChunkedUploader) CompleteMultipartUpload(ctx context.Context, uploadID string, parts []CompletedPart) error {
	var completedParts []types.CompletedPart
	
	for _, part := range parts {
		completedParts = append(completedParts, types.CompletedPart{
			PartNumber: aws.Int32(int32(part.PartNumber)),
			ETag:       aws.String(part.ETag),
		})
	}
	
	input := &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(scu.storage.bucket),
		Key:      aws.String(scu.path),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completedParts,
		},
	}
	
	_, err := scu.storage.client.CompleteMultipartUpload(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to complete multipart upload: %w", err)
	}
	
	return nil
}

// AbortMultipartUpload aborts a multipart upload
func (scu *S3ChunkedUploader) AbortMultipartUpload(ctx context.Context, uploadID string) error {
	input := &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(scu.storage.bucket),
		Key:      aws.String(scu.path),
		UploadId: aws.String(uploadID),
	}
	
	_, err := scu.storage.client.AbortMultipartUpload(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to abort multipart upload: %w", err)
	}
	
	return nil
}

// ListParts lists uploaded parts of a multipart upload
func (scu *S3ChunkedUploader) ListParts(ctx context.Context, uploadID string) ([]PartInfo, error) {
	input := &s3.ListPartsInput{
		Bucket:   aws.String(scu.storage.bucket),
		Key:      aws.String(scu.path),
		UploadId: aws.String(uploadID),
	}
	
	result, err := scu.storage.client.ListParts(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to list parts: %w", err)
	}
	
	var parts []PartInfo
	for _, part := range result.Parts {
		parts = append(parts, PartInfo{
			PartNumber:   int(*part.PartNumber),
			Size:         *part.Size,
			ETag:         strings.Trim(*part.ETag, "\""),
			LastModified: *part.LastModified,
		})
	}
	
	return parts, nil
}