package services

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/pyairtable/file-service/internal/config"
	"github.com/pyairtable/file-service/internal/models"
	"github.com/pyairtable/file-service/internal/repositories"
	"github.com/pyairtable/file-service/pkg/storage"
)

// UploadServiceInterface defines the interface for upload operations
type UploadServiceInterface interface {
	GeneratePresignedURL(ctx context.Context, req models.GeneratePresignedURLRequest) (*models.PresignedURLResponse, error)
	InitiateChunkedUpload(ctx context.Context, req models.ChunkedUploadInitRequest) (*models.ChunkedUploadInitResponse, error)
	GetChunkedUploadStatus(ctx context.Context, sessionID string) (*models.ChunkedUploadStatusResponse, error)
	CompleteChunkedUpload(ctx context.Context, req models.ChunkedUploadCompleteRequest) (*models.FileResponse, error)
	AbortChunkedUpload(ctx context.Context, sessionID string) error
}

// UploadService implements UploadServiceInterface
type UploadService struct {
	repos           *repositories.Repositories
	storageProvider storage.StorageProvider
	config          *config.Config
	logger          *slog.Logger
}

// NewUploadService creates a new upload service
func NewUploadService(
	repos *repositories.Repositories,
	storageProvider storage.StorageProvider,
	config *config.Config,
	logger *slog.Logger,
) UploadServiceInterface {
	return &UploadService{
		repos:           repos,
		storageProvider: storageProvider,
		config:          config,
		logger:          logger,
	}
}

// GeneratePresignedURL generates a presigned URL for direct upload
func (us *UploadService) GeneratePresignedURL(ctx context.Context, req models.GeneratePresignedURLRequest) (*models.PresignedURLResponse, error) {
	// Validate request
	if req.Size > us.config.Security.MaxUploadSize {
		return nil, fmt.Errorf("file size %d exceeds maximum allowed size %d", req.Size, us.config.Security.MaxUploadSize)
	}
	
	// Check quota
	allowed, err := us.repos.TenantQuotaRepo.CheckQuota(ctx, req.TenantID, req.Size, 1)
	if err != nil {
		us.logger.Error("Failed to check quota", "error", err)
	} else if !allowed {
		return nil, fmt.Errorf("quota exceeded for tenant %s", req.TenantID)
	}
	
	// Generate file path
	storagePath := us.generateFilePath(req.TenantID, req.UserID, req.Filename)
	
	// Create placeholder file record
	fileRecord := &models.File{
		TenantID:        req.TenantID,
		UserID:          req.UserID,
		Filename:        req.Filename,
		OriginalName:    req.Filename,
		MimeType:        req.ContentType,
		Size:            req.Size,
		StoragePath:     storagePath,
		StorageType:     models.StorageType(us.config.Storage.Provider),
		Status:          models.FileStatusUploaded,
		IsPublic:        req.IsPublic,
		ExpiresAt:       req.ExpiresAt,
		VirusScanStatus: models.VirusScanStatusPending,
		Metadata:        req.Metadata,
	}
	
	if fileRecord.Metadata == nil {
		fileRecord.Metadata = make(map[string]string)
	}
	fileRecord.Metadata["content-type"] = req.ContentType
	
	// Save file record
	if err := us.repos.FileRepo.Create(ctx, fileRecord); err != nil {
		return nil, fmt.Errorf("failed to create file record: %w", err)
	}
	
	// Generate presigned URL
	expiry := 15 * time.Minute // Default 15 minutes for upload
	uploadURL, err := us.storageProvider.GeneratePresignedURL(ctx, storagePath, "PUT", expiry)
	if err != nil {
		// Rollback: delete file record
		us.repos.FileRepo.Delete(ctx, fileRecord.ID)
		return nil, fmt.Errorf("failed to generate presigned URL: %w", err)
	}
	
	us.logger.Info("Generated presigned upload URL", 
		"file_id", fileRecord.ID,
		"tenant_id", req.TenantID,
		"filename", req.Filename)
	
	return &models.PresignedURLResponse{
		UploadURL: uploadURL,
		FileID:    fmt.Sprintf("%d", fileRecord.ID),
		ExpiresAt: time.Now().Add(expiry),
	}, nil
}

// InitiateChunkedUpload starts a chunked/multipart upload session
func (us *UploadService) InitiateChunkedUpload(ctx context.Context, req models.ChunkedUploadInitRequest) (*models.ChunkedUploadInitResponse, error) {
	// Validate request
	if req.TotalSize > us.config.Security.MaxUploadSize {
		return nil, fmt.Errorf("file size %d exceeds maximum allowed size %d", req.TotalSize, us.config.Security.MaxUploadSize)
	}
	
	if req.ChunkSize <= 0 {
		return nil, fmt.Errorf("chunk size must be greater than 0")
	}
	
	// Check quota
	allowed, err := us.repos.TenantQuotaRepo.CheckQuota(ctx, req.TenantID, req.TotalSize, 1)
	if err != nil {
		us.logger.Error("Failed to check quota", "error", err)
	} else if !allowed {
		return nil, fmt.Errorf("quota exceeded for tenant %s", req.TenantID)
	}
	
	// Calculate total chunks
	totalChunks := int((req.TotalSize + req.ChunkSize - 1) / req.ChunkSize)
	
	// Create upload session
	sessionID := uuid.New().String()
	session := &models.UploadSession{
		SessionID:    sessionID,
		TenantID:     req.TenantID,
		UserID:       req.UserID,
		Filename:     req.Filename,
		TotalSize:    req.TotalSize,
		ChunkSize:    req.ChunkSize,
		TotalChunks:  totalChunks,
		UploadedChunks: make(map[string]bool),
		Status:       models.SessionStatusActive,
		ExpiresAt:    time.Now().Add(24 * time.Hour), // 24 hour expiry
		Metadata:     req.Metadata,
	}
	
	if err := us.repos.UploadSessionRepo.Create(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to create upload session: %w", err)
	}
	
	// Generate upload URL (for first chunk or general upload endpoint)
	uploadURL := fmt.Sprintf("/files/upload/chunk/%s", sessionID)
	
	us.logger.Info("Initiated chunked upload session",
		"session_id", sessionID,
		"tenant_id", req.TenantID,
		"filename", req.Filename,
		"total_size", req.TotalSize,
		"total_chunks", totalChunks)
	
	return &models.ChunkedUploadInitResponse{
		SessionID:   sessionID,
		ChunkSize:   req.ChunkSize,
		TotalChunks: totalChunks,
		UploadURL:   uploadURL,
		ExpiresAt:   session.ExpiresAt,
	}, nil
}

// GetChunkedUploadStatus returns the status of a chunked upload session
func (us *UploadService) GetChunkedUploadStatus(ctx context.Context, sessionID string) (*models.ChunkedUploadStatusResponse, error) {
	session, err := us.repos.UploadSessionRepo.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	
	// Get chunk status
	chunkStatus, err := us.repos.UploadSessionRepo.GetChunkStatus(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get chunk status: %w", err)
	}
	
	// Calculate completed chunks and remaining chunks
	completedChunks := 0
	var remainingChunks []int
	
	for i := 1; i <= session.TotalChunks; i++ {
		chunkKey := fmt.Sprintf("chunk_%d", i)
		if chunkStatus[chunkKey] {
			completedChunks++
		} else {
			remainingChunks = append(remainingChunks, i)
		}
	}
	
	return &models.ChunkedUploadStatusResponse{
		SessionID:       sessionID,
		Status:          session.Status,
		TotalChunks:     session.TotalChunks,
		UploadedChunks:  chunkStatus,
		CompletedChunks: completedChunks,
		RemainingChunks: remainingChunks,
		ExpiresAt:       session.ExpiresAt,
	}, nil
}

// CompleteChunkedUpload finalizes a chunked upload
func (us *UploadService) CompleteChunkedUpload(ctx context.Context, req models.ChunkedUploadCompleteRequest) (*models.FileResponse, error) {
	session, err := us.repos.UploadSessionRepo.GetByID(ctx, req.SessionID)
	if err != nil {
		return nil, err
	}
	
	if session.Status != models.SessionStatusActive {
		return nil, fmt.Errorf("upload session is not active: %s", session.Status)
	}
	
	// Check if all chunks are uploaded
	isComplete, err := us.repos.UploadSessionRepo.IsSessionComplete(ctx, req.SessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to check session completion: %w", err)
	}
	
	if !isComplete {
		return nil, fmt.Errorf("not all chunks have been uploaded")
	}
	
	// Here you would typically:
	// 1. Assemble chunks into final file (implementation depends on storage provider)
	// 2. Calculate file hash
	// 3. Validate file integrity
	// 4. Move file to final location
	
	// For now, create the file record
	storagePath := us.generateFilePath(session.TenantID, session.UserID, session.Filename)
	
	fileRecord := &models.File{
		TenantID:        session.TenantID,
		UserID:          session.UserID,
		Filename:        session.Filename,
		OriginalName:    session.Filename,
		MimeType:        session.Metadata["content-type"],
		Size:            session.TotalSize,
		StoragePath:     storagePath,
		StorageType:     models.StorageType(us.config.Storage.Provider),
		Status:          models.FileStatusReady,
		VirusScanStatus: models.VirusScanStatusPending,
		Metadata:        session.Metadata,
	}
	
	// Calculate hash (in real implementation, you'd read the assembled file)
	fileRecord.Hash = fmt.Sprintf("chunked_%s", req.SessionID) // Placeholder
	
	if err := us.repos.FileRepo.Create(ctx, fileRecord); err != nil {
		return nil, fmt.Errorf("failed to create file record: %w", err)
	}
	
	// Mark session as completed
	session.Status = models.SessionStatusCompleted
	if err := us.repos.UploadSessionRepo.Update(ctx, session); err != nil {
		us.logger.Error("Failed to update session status", "error", err)
	}
	
	// Update quota usage
	us.repos.TenantQuotaRepo.UpdateUsage(ctx, session.TenantID, session.TotalSize, 1)
	
	us.logger.Info("Completed chunked upload",
		"session_id", req.SessionID,
		"file_id", fileRecord.ID,
		"total_size", session.TotalSize)
	
	// Convert to response
	return &models.FileResponse{
		ID:              fileRecord.ID,
		TenantID:        fileRecord.TenantID,
		UserID:          fileRecord.UserID,
		Filename:        fileRecord.Filename,
		OriginalName:    fileRecord.OriginalName,
		MimeType:        fileRecord.MimeType,
		Size:            fileRecord.Size,
		Hash:            fileRecord.Hash,
		StorageType:     fileRecord.StorageType,
		Status:          fileRecord.Status,
		Metadata:        fileRecord.Metadata,
		VirusScanStatus: fileRecord.VirusScanStatus,
		CreatedAt:       fileRecord.CreatedAt,
		UpdatedAt:       fileRecord.UpdatedAt,
	}, nil
}

// AbortChunkedUpload cancels a chunked upload session
func (us *UploadService) AbortChunkedUpload(ctx context.Context, sessionID string) error {
	session, err := us.repos.UploadSessionRepo.GetByID(ctx, sessionID)
	if err != nil {
		return err
	}
	
	// Clean up any uploaded chunks (implementation depends on storage provider)
	// For now, just mark session as cancelled
	session.Status = models.SessionStatusCancelled
	if err := us.repos.UploadSessionRepo.Update(ctx, session); err != nil {
		return fmt.Errorf("failed to update session status: %w", err)
	}
	
	us.logger.Info("Aborted chunked upload session", "session_id", sessionID)
	
	return nil
}

// Helper methods

func (us *UploadService) generateFilePath(tenantID, userID, filename string) string {
	// Same logic as in FileService
	uuid := uuid.New().String()
	date := time.Now().Format("2006/01/02")
	return fmt.Sprintf("%s/%s/%s/%s_%s", tenantID, userID, date, uuid, filename)
}