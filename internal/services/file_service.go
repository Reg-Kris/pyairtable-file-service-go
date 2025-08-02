package services

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"github.com/google/uuid"
	"github.com/pyairtable/file-service/internal/config"
	"github.com/pyairtable/file-service/internal/models"
	"github.com/pyairtable/file-service/internal/repositories"
	"github.com/pyairtable/file-service/pkg/processor"
	"github.com/pyairtable/file-service/pkg/storage"
)

// FileServiceInterface defines the interface for file operations
type FileServiceInterface interface {
	UploadFile(ctx context.Context, req models.UploadFileRequest, file multipart.File, header *multipart.FileHeader) (*models.FileResponse, error)
	GetFile(ctx context.Context, id uint, userID string) (*models.FileResponse, error)
	GetFileByHash(ctx context.Context, hash string) (*models.FileResponse, error)
	UpdateFile(ctx context.Context, id uint, userID string, updates map[string]interface{}) (*models.FileResponse, error)
	DeleteFile(ctx context.Context, id uint, userID string) error
	ListFiles(ctx context.Context, req models.ListFilesRequest) (*models.FileListResponse, error)
	GenerateDownloadURL(ctx context.Context, id uint, userID string, expiry time.Duration) (*models.DownloadURLResponse, error)
	GetFileStats(ctx context.Context, tenantID string) (*models.FileStatsResponse, error)
	ValidateFile(ctx context.Context, file multipart.File, header *multipart.FileHeader) error
	GenerateFilePath(tenantID, userID, filename string) string
	CalculateFileHash(reader io.Reader) (string, error)
}

// FileService implements FileServiceInterface
type FileService struct {
	repos           *repositories.Repositories
	storageProvider storage.StorageProvider
	processor       processor.FileProcessor
	config          *config.Config
	logger          *slog.Logger
}

// NewFileService creates a new file service
func NewFileService(
	repos *repositories.Repositories,
	storageProvider storage.StorageProvider,
	processor processor.FileProcessor,
	config *config.Config,
	logger *slog.Logger,
) FileServiceInterface {
	return &FileService{
		repos:           repos,
		storageProvider: storageProvider,
		processor:       processor,
		config:          config,
		logger:          logger,
	}
}

// UploadFile handles file upload with validation, deduplication, and storage
func (fs *FileService) UploadFile(ctx context.Context, req models.UploadFileRequest, file multipart.File, header *multipart.FileHeader) (*models.FileResponse, error) {
	// Validate the file
	if err := fs.ValidateFile(ctx, file, header); err != nil {
		return nil, fmt.Errorf("file validation failed: %w", err)
	}
	
	// Check quota before processing
	allowed, err := fs.repos.TenantQuotaRepo.CheckQuota(ctx, req.TenantID, header.Size, 1)
	if err != nil {
		fs.logger.Error("Failed to check quota", "error", err)
	} else if !allowed {
		return nil, fmt.Errorf("quota exceeded for tenant %s", req.TenantID)
	}
	
	// Reset file reader
	file.Seek(0, 0)
	
	// Calculate file hash for deduplication
	hash, err := fs.CalculateFileHash(file)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate file hash: %w", err)
	}
	
	// Check for existing file with same hash
	existingFile, err := fs.repos.FileRepo.GetByHash(ctx, hash)
	if err != nil {
		fs.logger.Error("Failed to check for duplicate file", "error", err)
	}
	
	if existingFile != nil {
		// File already exists, return reference to existing file
		fs.logger.Info("Duplicate file detected, returning existing file", "hash", hash, "existing_id", existingFile.ID)
		
		// Update access time and download count
		fs.repos.FileRepo.UpdateAccessTime(ctx, existingFile.ID)
		
		return fs.fileToResponse(existingFile), nil
	}
	
	// Reset file reader again
	file.Seek(0, 0)
	
	// Detect MIME type
	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		// Detect MIME type from file content
		buffer := make([]byte, 512)
		n, _ := file.Read(buffer)
		mtype := mimetype.Detect(buffer[:n])
		mimeType = mtype.String()
		file.Seek(0, 0)
	}
	
	// Generate storage path
	storagePath := fs.GenerateFilePath(req.TenantID, req.UserID, req.Filename)
	
	// Create file record
	fileRecord := &models.File{
		TenantID:        req.TenantID,
		UserID:          req.UserID,
		Filename:        req.Filename,
		OriginalName:    header.Filename,
		MimeType:        mimeType,
		Size:            header.Size,
		Hash:            hash,
		StoragePath:     storagePath,
		StorageType:     models.StorageType(fs.config.Storage.Provider),
		Status:          models.FileStatusUploaded,
		IsPublic:        req.IsPublic,
		ExpiresAt:       req.ExpiresAt,
		VirusScanStatus: models.VirusScanStatusPending,
		Metadata:        req.Metadata,
	}
	
	if fileRecord.Metadata == nil {
		fileRecord.Metadata = make(map[string]string)
	}
	fileRecord.Metadata["content-type"] = mimeType
	
	// Extract metadata if it's an image
	if processor.IsImageMimeType(mimeType) {
		metadata, err := fs.processor.ExtractMetadata(ctx, file, mimeType)
		if err == nil {
			if width, ok := metadata["width"].(int); ok {
				fileRecord.Width = &width
			}
			if height, ok := metadata["height"].(int); ok {
				fileRecord.Height = &height
			}
		}
		file.Seek(0, 0)
	}
	
	// Save file record to database
	if err := fs.repos.FileRepo.Create(ctx, fileRecord); err != nil {
		return nil, fmt.Errorf("failed to create file record: %w", err)
	}
	
	// Upload file to storage
	if err := fs.storageProvider.Upload(ctx, storagePath, file, fileRecord.Metadata); err != nil {
		// Rollback: delete file record
		fs.repos.FileRepo.Delete(ctx, fileRecord.ID)
		return nil, fmt.Errorf("failed to upload file to storage: %w", err)
	}
	
	// Update quota usage
	fs.repos.TenantQuotaRepo.UpdateUsage(ctx, req.TenantID, header.Size, 1)
	
	// Create tags if provided
	if len(req.Tags) > 0 {
		for _, tag := range req.Tags {
			tagRecord := &models.FileTag{
				FileID: fileRecord.ID,
				Tag:    tag,
			}
			fs.repos.FileRepo.Create(ctx, tagRecord) // Using file repo for simplicity, could have separate tag repo
		}
	}
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID:    fileRecord.ID,
		UserID:    req.UserID,
		Action:    "upload",
		IPAddress: "", // Would be set by handler
		UserAgent: "", // Would be set by handler
	}
	fs.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	// Schedule background processing jobs
	fs.scheduleProcessingJobs(ctx, fileRecord)
	
	fs.logger.Info("File uploaded successfully", 
		"file_id", fileRecord.ID, 
		"filename", req.Filename, 
		"size", header.Size,
		"tenant_id", req.TenantID)
	
	return fs.fileToResponse(fileRecord), nil
}

// GetFile retrieves a file by ID
func (fs *FileService) GetFile(ctx context.Context, id uint, userID string) (*models.FileResponse, error) {
	file, err := fs.repos.FileRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	
	// Check access permissions (simplified - in production you'd have more complex ACL)
	if file.UserID != userID && !file.IsPublic {
		return nil, fmt.Errorf("access denied to file %d", id)
	}
	
	// Update access time
	fs.repos.FileRepo.UpdateAccessTime(ctx, id)
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID: id,
		UserID: userID,
		Action: "view",
	}
	fs.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	return fs.fileToResponse(file), nil
}

// GetFileByHash retrieves a file by hash
func (fs *FileService) GetFileByHash(ctx context.Context, hash string) (*models.FileResponse, error) {
	file, err := fs.repos.FileRepo.GetByHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	
	if file == nil {
		return nil, fmt.Errorf("file not found with hash %s", hash)
	}
	
	return fs.fileToResponse(file), nil
}

// UpdateFile updates file metadata
func (fs *FileService) UpdateFile(ctx context.Context, id uint, userID string, updates map[string]interface{}) (*models.FileResponse, error) {
	file, err := fs.repos.FileRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	
	// Check permissions
	if file.UserID != userID {
		return nil, fmt.Errorf("access denied to file %d", id)
	}
	
	// Apply updates (simplified - in production you'd validate each field)
	if filename, ok := updates["filename"].(string); ok {
		file.Filename = filename
	}
	if isPublic, ok := updates["is_public"].(bool); ok {
		file.IsPublic = isPublic
	}
	if expiresAt, ok := updates["expires_at"].(*time.Time); ok {
		file.ExpiresAt = expiresAt
	}
	
	if err := fs.repos.FileRepo.Update(ctx, file); err != nil {
		return nil, fmt.Errorf("failed to update file: %w", err)
	}
	
	return fs.fileToResponse(file), nil
}

// DeleteFile deletes a file
func (fs *FileService) DeleteFile(ctx context.Context, id uint, userID string) error {
	file, err := fs.repos.FileRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	
	// Check permissions
	if file.UserID != userID {
		return fmt.Errorf("access denied to file %d", id)
	}
	
	// Delete from storage
	if err := fs.storageProvider.Delete(ctx, file.StoragePath); err != nil {
		fs.logger.Error("Failed to delete file from storage", "error", err, "path", file.StoragePath)
		// Continue with database deletion even if storage deletion fails
	}
	
	// Update file status instead of hard delete (for audit purposes)
	file.Status = models.FileStatusDeleted
	if err := fs.repos.FileRepo.Update(ctx, file); err != nil {
		return fmt.Errorf("failed to mark file as deleted: %w", err)
	}
	
	// Update quota usage
	fs.repos.TenantQuotaRepo.UpdateUsage(ctx, file.TenantID, -file.Size, -1)
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID: id,
		UserID: userID,
		Action: "delete",
	}
	fs.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	fs.logger.Info("File deleted", "file_id", id, "tenant_id", file.TenantID)
	
	return nil
}

// ListFiles lists files with filtering and pagination
func (fs *FileService) ListFiles(ctx context.Context, req models.ListFilesRequest) (*models.FileListResponse, error) {
	// Set defaults
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}
	
	offset := (req.Page - 1) * req.PageSize
	
	// Build filters
	filters := repositories.FileFilters{
		TenantID:      req.TenantID,
		UserID:        req.UserID,
		MimeType:      req.MimeType,
		Tags:          req.Tags,
		CreatedAfter:  req.CreatedAfter,
		CreatedBefore: req.CreatedBefore,
	}
	
	if req.Status != "" {
		filters.Status = models.FileStatus(req.Status)
	}
	
	files, total, err := fs.repos.FileRepo.List(ctx, filters, req.PageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list files: %w", err)
	}
	
	// Convert to response format
	fileResponses := make([]models.FileResponse, len(files))
	for i, file := range files {
		fileResponses[i] = *fs.fileToResponse(&file)
	}
	
	totalPages := int((total + int64(req.PageSize) - 1) / int64(req.PageSize))
	
	return &models.FileListResponse{
		Files:      fileResponses,
		Total:      total,
		Page:       req.Page,
		PageSize:   req.PageSize,
		TotalPages: totalPages,
	}, nil
}

// GenerateDownloadURL generates a secure download URL
func (fs *FileService) GenerateDownloadURL(ctx context.Context, id uint, userID string, expiry time.Duration) (*models.DownloadURLResponse, error) {
	file, err := fs.repos.FileRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	
	// Check permissions
	if file.UserID != userID && !file.IsPublic {
		return nil, fmt.Errorf("access denied to file %d", id)
	}
	
	// Check if file has expired
	if file.ExpiresAt != nil && file.ExpiresAt.Before(time.Now()) {
		return nil, fmt.Errorf("file has expired")
	}
	
	// Generate download URL
	downloadURL, err := fs.storageProvider.GeneratePresignedURL(ctx, file.StoragePath, "GET", expiry)
	if err != nil {
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}
	
	// Update access time
	fs.repos.FileRepo.UpdateAccessTime(ctx, id)
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID: id,
		UserID: userID,
		Action: "download",
	}
	fs.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	return &models.DownloadURLResponse{
		DownloadURL: downloadURL,
		ExpiresAt:   time.Now().Add(expiry),
	}, nil
}

// GetFileStats returns statistics about files for a tenant
func (fs *FileService) GetFileStats(ctx context.Context, tenantID string) (*models.FileStatsResponse, error) {
	// This would be implemented with more complex queries
	// For now, return basic stats
	totalSize, totalFiles, err := fs.repos.FileRepo.GetStorageUsageByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	
	return &models.FileStatsResponse{
		TotalFiles: totalFiles,
		TotalSize:  totalSize,
		FilesByType: make(map[string]int64),
		FilesByStatus: make(map[models.FileStatus]int64),
		SizeByType: make(map[string]int64),
		UploadTrends: []models.DailyUploadStats{},
	}, nil
}

// ValidateFile validates uploaded files
func (fs *FileService) ValidateFile(ctx context.Context, file multipart.File, header *multipart.FileHeader) error {
	// Check file size
	if header.Size > fs.config.Security.MaxUploadSize {
		return fmt.Errorf("file size %d exceeds maximum allowed size %d", header.Size, fs.config.Security.MaxUploadSize)
	}
	
	// Check file extension if blocked extensions are configured
	if len(fs.config.Security.BlockedExtensions) > 0 {
		ext := strings.ToLower(filepath.Ext(header.Filename))
		for _, blockedExt := range fs.config.Security.BlockedExtensions {
			if ext == strings.ToLower(blockedExt) {
				return fmt.Errorf("file extension %s is not allowed", ext)
			}
		}
	}
	
	// Check MIME type if allowed types are configured
	if len(fs.config.Security.AllowedMimeTypes) > 0 && fs.config.Security.AllowedMimeTypes[0] != "" {
		// Read first 512 bytes to detect MIME type
		buffer := make([]byte, 512)
		n, _ := file.Read(buffer)
		mtype := mimetype.Detect(buffer[:n])
		file.Seek(0, 0)
		
		allowed := false
		for _, allowedType := range fs.config.Security.AllowedMimeTypes {
			if mtype.Is(allowedType) {
				allowed = true
				break
			}
		}
		
		if !allowed {
			return fmt.Errorf("MIME type %s is not allowed", mtype.String())
		}
	}
	
	return nil
}

// GenerateFilePath generates a storage path for a file
func (fs *FileService) GenerateFilePath(tenantID, userID, filename string) string {
	// Generate a unique filename to avoid conflicts
	uuid := uuid.New().String()
	ext := filepath.Ext(filename)
	uniqueFilename := fmt.Sprintf("%s%s", uuid, ext)
	
	// Organize files by tenant/user/date
	date := time.Now().Format("2006/01/02")
	return filepath.Join(tenantID, userID, date, uniqueFilename)
}

// CalculateFileHash calculates SHA-256 hash of file content
func (fs *FileService) CalculateFileHash(reader io.Reader) (string, error) {
	hasher := sha256.New()
	if _, err := io.Copy(hasher, reader); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hasher.Sum(nil)), nil
}

// Helper methods

func (fs *FileService) fileToResponse(file *models.File) *models.FileResponse {
	tags := make([]string, len(file.Tags))
	for i, tag := range file.Tags {
		tags[i] = tag.Tag
	}
	
	return &models.FileResponse{
		ID:               file.ID,
		TenantID:         file.TenantID,
		UserID:           file.UserID,
		Filename:         file.Filename,
		OriginalName:     file.OriginalName,
		MimeType:         file.MimeType,
		Size:             file.Size,
		Hash:             file.Hash,
		StorageType:      file.StorageType,
		Status:           file.Status,
		Metadata:         file.Metadata,
		Tags:             tags,
		Width:            file.Width,
		Height:           file.Height,
		Duration:         file.Duration,
		PageCount:        file.PageCount,
		IsPublic:         file.IsPublic,
		ExpiresAt:        file.ExpiresAt,
		DownloadCount:    file.DownloadCount,
		LastAccessedAt:   file.LastAccessedAt,
		VirusScanStatus:  file.VirusScanStatus,
		CreatedAt:        file.CreatedAt,
		UpdatedAt:        file.UpdatedAt,
	}
}

func (fs *FileService) scheduleProcessingJobs(ctx context.Context, file *models.File) {
	// Schedule virus scan if enabled
	if fs.config.Security.EnableVirusScan {
		job := &models.ProcessingJob{
			FileID:  file.ID,
			JobType: models.JobTypeVirusScan,
			Status:  models.JobStatusPending,
		}
		fs.repos.ProcessingJobRepo.Create(ctx, job)
	}
	
	// Schedule thumbnail generation for images
	if processor.IsImageMimeType(file.MimeType) {
		job := &models.ProcessingJob{
			FileID:  file.ID,
			JobType: models.JobTypeThumbnail,
			Status:  models.JobStatusPending,
			Parameters: map[string]interface{}{
				"width":   200,
				"height":  200,
				"quality": 85,
			},
		}
		fs.repos.ProcessingJobRepo.Create(ctx, job)
	}
	
	// Schedule metadata extraction
	job := &models.ProcessingJob{
		FileID:  file.ID,
		JobType: models.JobTypeMetadataExtract,
		Status:  models.JobStatusPending,
	}
	fs.repos.ProcessingJobRepo.Create(ctx, job)
}