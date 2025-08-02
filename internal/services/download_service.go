package services

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/pyairtable/file-service/internal/config"
	"github.com/pyairtable/file-service/internal/models"
	"github.com/pyairtable/file-service/internal/repositories"
	"github.com/pyairtable/file-service/pkg/storage"
)

// DownloadServiceInterface defines the interface for download operations
type DownloadServiceInterface interface {
	GetDownloadURL(ctx context.Context, fileID uint, userID string, expiry time.Duration) (*models.DownloadURLResponse, error)
	StreamFile(ctx context.Context, fileID uint, userID string) (io.ReadCloser, *models.File, error)
	GetThumbnail(ctx context.Context, fileID uint, userID string) (io.ReadCloser, error)
}

// DownloadService implements DownloadServiceInterface
type DownloadService struct {
	repos           *repositories.Repositories
	storageProvider storage.StorageProvider
	config          *config.Config
	logger          *slog.Logger
}

// NewDownloadService creates a new download service
func NewDownloadService(
	repos *repositories.Repositories,
	storageProvider storage.StorageProvider,
	config *config.Config,
	logger *slog.Logger,
) DownloadServiceInterface {
	return &DownloadService{
		repos:           repos,
		storageProvider: storageProvider,
		config:          config,
		logger:          logger,
	}
}

// GetDownloadURL generates a secure download URL
func (ds *DownloadService) GetDownloadURL(ctx context.Context, fileID uint, userID string, expiry time.Duration) (*models.DownloadURLResponse, error) {
	file, err := ds.repos.FileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	
	// Check access permissions
	if !ds.hasAccess(file, userID) {
		return nil, fmt.Errorf("access denied to file %d", fileID)
	}
	
	// Check if file has expired
	if file.ExpiresAt != nil && file.ExpiresAt.Before(time.Now()) {
		return nil, fmt.Errorf("file has expired")
	}
	
	// Check file status
	if file.Status == models.FileStatusDeleted {
		return nil, fmt.Errorf("file has been deleted")
	}
	
	if file.Status == models.FileStatusError {
		return nil, fmt.Errorf("file is in error state")
	}
	
	// Generate download URL
	downloadURL, err := ds.storageProvider.GeneratePresignedURL(ctx, file.StoragePath, "GET", expiry)
	if err != nil {
		return nil, fmt.Errorf("failed to generate download URL: %w", err)
	}
	
	// Update access statistics
	ds.repos.FileRepo.UpdateAccessTime(ctx, fileID)
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID: fileID,
		UserID: userID,
		Action: "download",
	}
	ds.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	ds.logger.Info("Generated download URL", 
		"file_id", fileID,
		"user_id", userID,
		"expires_at", time.Now().Add(expiry))
	
	return &models.DownloadURLResponse{
		DownloadURL: downloadURL,
		ExpiresAt:   time.Now().Add(expiry),
	}, nil
}

// StreamFile returns a stream to read file content directly
func (ds *DownloadService) StreamFile(ctx context.Context, fileID uint, userID string) (io.ReadCloser, *models.File, error) {
	file, err := ds.repos.FileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	
	// Check access permissions
	if !ds.hasAccess(file, userID) {
		return nil, nil, fmt.Errorf("access denied to file %d", fileID)
	}
	
	// Check if file has expired
	if file.ExpiresAt != nil && file.ExpiresAt.Before(time.Now()) {
		return nil, nil, fmt.Errorf("file has expired")
	}
	
	// Check file status
	if file.Status == models.FileStatusDeleted {
		return nil, nil, fmt.Errorf("file has been deleted")
	}
	
	if file.Status == models.FileStatusError {
		return nil, nil, fmt.Errorf("file is in error state")
	}
	
	// Get file stream from storage
	reader, err := ds.storageProvider.Download(ctx, file.StoragePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to download file from storage: %w", err)
	}
	
	// Update access statistics
	ds.repos.FileRepo.UpdateAccessTime(ctx, fileID)
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID: fileID,
		UserID: userID,
		Action: "stream",
	}
	ds.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	ds.logger.Info("Streaming file", 
		"file_id", fileID,
		"user_id", userID,
		"size", file.Size)
	
	return reader, file, nil
}

// GetThumbnail returns a thumbnail for an image file
func (ds *DownloadService) GetThumbnail(ctx context.Context, fileID uint, userID string) (io.ReadCloser, error) {
	file, err := ds.repos.FileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	
	// Check access permissions
	if !ds.hasAccess(file, userID) {
		return nil, fmt.Errorf("access denied to file %d", fileID)
	}
	
	// Check if file has expired
	if file.ExpiresAt != nil && file.ExpiresAt.Before(time.Now()) {
		return nil, fmt.Errorf("file has expired")
	}
	
	// Check if file is an image
	if !ds.isImageFile(file.MimeType) {
		return nil, fmt.Errorf("thumbnails are only available for image files")
	}
	
	// Look for existing thumbnail processing job
	jobs, err := ds.repos.ProcessingJobRepo.GetByFileID(ctx, fileID)
	if err != nil {
		ds.logger.Error("Failed to get processing jobs", "error", err)
	}
	
	var thumbnailPath string
	for _, job := range jobs {
		if job.JobType == models.JobTypeThumbnail && job.Status == models.JobStatusCompleted {
			thumbnailPath = job.ResultPath
			break
		}
	}
	
	if thumbnailPath == "" {
		// Thumbnail not available, generate one on the fly or return error
		return nil, fmt.Errorf("thumbnail not available for file %d", fileID)
	}
	
	// Get thumbnail from storage
	reader, err := ds.storageProvider.Download(ctx, thumbnailPath)
	if err != nil {
		return nil, fmt.Errorf("failed to download thumbnail: %w", err)
	}
	
	// Log access
	accessLog := &models.FileAccessLog{
		FileID: fileID,
		UserID: userID,
		Action: "thumbnail",
	}
	ds.repos.FileAccessLogRepo.Create(ctx, accessLog)
	
	ds.logger.Info("Serving thumbnail", 
		"file_id", fileID,
		"user_id", userID)
	
	return reader, nil
}

// Helper methods

func (ds *DownloadService) hasAccess(file *models.File, userID string) bool {
	// Check if user owns the file or if file is public
	return file.UserID == userID || file.IsPublic
}

func (ds *DownloadService) isImageFile(mimeType string) bool {
	switch mimeType {
	case "image/jpeg", "image/jpg", "image/png", "image/gif", "image/webp", "image/tiff", "image/bmp":
		return true
	default:
		return false
	}
}