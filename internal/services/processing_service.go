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
	"github.com/pyairtable/file-service/pkg/processor"
	"github.com/pyairtable/file-service/pkg/storage"
)

// ProcessingServiceInterface defines the interface for file processing operations
type ProcessingServiceInterface interface {
	ProcessFile(ctx context.Context, fileID uint, req models.ProcessFileRequest) (*models.ProcessingJobResponse, error)
	GetProcessingJob(ctx context.Context, jobID uint) (*models.ProcessingJobResponse, error)
	GetFileProcessingJobs(ctx context.Context, fileID uint) ([]models.ProcessingJobResponse, error)
	StartJobWorker(ctx context.Context) error
	ProcessPendingJobs(ctx context.Context, limit int) error
}

// ProcessingService implements ProcessingServiceInterface
type ProcessingService struct {
	repos           *repositories.Repositories
	storageProvider storage.StorageProvider
	processor       processor.FileProcessor
	config          *config.Config
	logger          *slog.Logger
}

// NewProcessingService creates a new processing service
func NewProcessingService(
	repos *repositories.Repositories,
	storageProvider storage.StorageProvider,
	processor processor.FileProcessor,
	config *config.Config,
	logger *slog.Logger,
) ProcessingServiceInterface {
	return &ProcessingService{
		repos:           repos,
		storageProvider: storageProvider,
		processor:       processor,
		config:          config,
		logger:          logger,
	}
}

// ProcessFile creates a new processing job for a file
func (ps *ProcessingService) ProcessFile(ctx context.Context, fileID uint, req models.ProcessFileRequest) (*models.ProcessingJobResponse, error) {
	// Get file to ensure it exists and is accessible
	file, err := ps.repos.FileRepo.GetByID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	
	// Validate job type
	if !ps.isValidJobType(req.JobType, file.MimeType) {
		return nil, fmt.Errorf("job type %s is not valid for file type %s", req.JobType, file.MimeType)
	}
	
	// Create processing job
	job := &models.ProcessingJob{
		FileID:     fileID,
		JobType:    req.JobType,
		Status:     models.JobStatusPending,
		Parameters: req.Parameters,
	}
	
	if err := ps.repos.ProcessingJobRepo.Create(ctx, job); err != nil {
		return nil, fmt.Errorf("failed to create processing job: %w", err)
	}
	
	ps.logger.Info("Created processing job", 
		"job_id", job.ID,
		"file_id", fileID,
		"job_type", req.JobType)
	
	return ps.jobToResponse(job), nil
}

// GetProcessingJob retrieves a processing job by ID
func (ps *ProcessingService) GetProcessingJob(ctx context.Context, jobID uint) (*models.ProcessingJobResponse, error) {
	job, err := ps.repos.ProcessingJobRepo.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}
	
	return ps.jobToResponse(job), nil
}

// GetFileProcessingJobs retrieves all processing jobs for a file
func (ps *ProcessingService) GetFileProcessingJobs(ctx context.Context, fileID uint) ([]models.ProcessingJobResponse, error) {
	jobs, err := ps.repos.ProcessingJobRepo.GetByFileID(ctx, fileID)
	if err != nil {
		return nil, err
	}
	
	responses := make([]models.ProcessingJobResponse, len(jobs))
	for i, job := range jobs {
		responses[i] = *ps.jobToResponse(&job)
	}
	
	return responses, nil
}

// StartJobWorker starts a background worker to process jobs
func (ps *ProcessingService) StartJobWorker(ctx context.Context) error {
	ps.logger.Info("Starting processing job worker")
	
	ticker := time.NewTicker(10 * time.Second) // Check for jobs every 10 seconds
	defer ticker.Stop()
	
	for {
		select {
		case <-ctx.Done():
			ps.logger.Info("Stopping processing job worker")
			return ctx.Err()
		case <-ticker.C:
			if err := ps.ProcessPendingJobs(ctx, ps.config.Processing.WorkerCount); err != nil {
				ps.logger.Error("Failed to process pending jobs", "error", err)
			}
		}
	}
}

// ProcessPendingJobs processes pending jobs
func (ps *ProcessingService) ProcessPendingJobs(ctx context.Context, limit int) error {
	jobs, err := ps.repos.ProcessingJobRepo.GetPendingJobs(ctx, limit)
	if err != nil {
		return fmt.Errorf("failed to get pending jobs: %w", err)
	}
	
	for _, job := range jobs {
		if err := ps.processJob(ctx, &job); err != nil {
			ps.logger.Error("Failed to process job", 
				"job_id", job.ID, 
				"error", err)
		}
	}
	
	return nil
}

// processJob processes a single job
func (ps *ProcessingService) processJob(ctx context.Context, job *models.ProcessingJob) error {
	// Mark job as running
	if err := ps.repos.ProcessingJobRepo.MarkJobStarted(ctx, job.ID); err != nil {
		return fmt.Errorf("failed to mark job as started: %w", err)
	}
	
	ps.logger.Info("Processing job", 
		"job_id", job.ID,
		"file_id", job.FileID,
		"job_type", job.JobType)
	
	// Get file
	file, err := ps.repos.FileRepo.GetByID(ctx, job.FileID)
	if err != nil {
		ps.repos.ProcessingJobRepo.MarkJobFailed(ctx, job.ID, fmt.Sprintf("Failed to get file: %v", err))
		return err
	}
	
	// Download file from storage
	reader, err := ps.storageProvider.Download(ctx, file.StoragePath)
	if err != nil {
		ps.repos.ProcessingJobRepo.MarkJobFailed(ctx, job.ID, fmt.Sprintf("Failed to download file: %v", err))
		return err
	}
	defer reader.Close()
	
	var resultPath string
	
	// Process based on job type
	switch job.JobType {
	case models.JobTypeVirusScan:
		resultPath, err = ps.processVirusScan(ctx, reader, file, job)
		
	case models.JobTypeThumbnail:
		resultPath, err = ps.processThumbnail(ctx, reader, file, job)
		
	case models.JobTypeImageResize:
		resultPath, err = ps.processImageResize(ctx, reader, file, job)
		
	case models.JobTypeImageCrop:
		resultPath, err = ps.processImageCrop(ctx, reader, file, job)
		
	case models.JobTypeImageConvert:
		resultPath, err = ps.processImageConvert(ctx, reader, file, job)
		
	case models.JobTypeMetadataExtract:
		resultPath, err = ps.processMetadataExtract(ctx, reader, file, job)
		
	default:
		err = fmt.Errorf("unsupported job type: %s", job.JobType)
	}
	
	if err != nil {
		ps.repos.ProcessingJobRepo.MarkJobFailed(ctx, job.ID, err.Error())
		return err
	}
	
	// Mark job as completed
	if err := ps.repos.ProcessingJobRepo.MarkJobCompleted(ctx, job.ID, resultPath); err != nil {
		return fmt.Errorf("failed to mark job as completed: %w", err)
	}
	
	ps.logger.Info("Completed processing job", 
		"job_id", job.ID,
		"file_id", job.FileID,
		"result_path", resultPath)
	
	return nil
}

// Job processing methods

func (ps *ProcessingService) processVirusScan(ctx context.Context, reader io.ReadCloser, file *models.File, job *models.ProcessingJob) (string, error) {
	result, err := ps.processor.ScanForVirus(ctx, reader)
	if err != nil {
		return "", err
	}
	
	// Update file virus scan status
	if result.Clean {
		file.VirusScanStatus = models.VirusScanStatusClean
	} else {
		file.VirusScanStatus = models.VirusScanStatusThreat
		file.VirusScanResult = fmt.Sprintf("Threats: %v", result.Threats)
	}
	
	ps.repos.FileRepo.Update(ctx, file)
	
	return "", nil // No result file for virus scan
}

func (ps *ProcessingService) processThumbnail(ctx context.Context, reader io.ReadCloser, file *models.File, job *models.ProcessingJob) (string, error) {
	// Extract parameters
	width := 200
	height := 200
	quality := 85
	
	if w, ok := job.Parameters["width"].(float64); ok {
		width = int(w)
	}
	if h, ok := job.Parameters["height"].(float64); ok {
		height = int(h)
	}
	if q, ok := job.Parameters["quality"].(float64); ok {
		quality = int(q)
	}
	
	options := processor.ThumbnailOptions{
		Width:   width,
		Height:  height,
		Quality: quality,
		Format:  "jpeg",
		Crop:    true,
	}
	
	thumbnail, err := ps.processor.GenerateThumbnail(ctx, reader, options)
	if err != nil {
		return "", err
	}
	
	// Generate thumbnail path
	thumbnailPath := fmt.Sprintf("%s_thumbnail_%dx%d.jpg", file.StoragePath, width, height)
	
	// Upload thumbnail
	metadata := map[string]string{
		"content-type": "image/jpeg",
		"source-file":  fmt.Sprintf("%d", file.ID),
	}
	
	if err := ps.storageProvider.Upload(ctx, thumbnailPath, thumbnail, metadata); err != nil {
		return "", err
	}
	
	return thumbnailPath, nil
}

func (ps *ProcessingService) processImageResize(ctx context.Context, reader io.ReadCloser, file *models.File, job *models.ProcessingJob) (string, error) {
	// Extract parameters
	width := 800
	height := 600
	quality := 85
	
	if w, ok := job.Parameters["width"].(float64); ok {
		width = int(w)
	}
	if h, ok := job.Parameters["height"].(float64); ok {
		height = int(h)
	}
	if q, ok := job.Parameters["quality"].(float64); ok {
		quality = int(q)
	}
	
	options := processor.ImageProcessingOptions{
		Operation: "resize",
		Width:     width,
		Height:    height,
		Quality:   quality,
		Format:    "jpeg",
	}
	
	processed, err := ps.processor.ProcessImage(ctx, reader, options)
	if err != nil {
		return "", err
	}
	
	// Generate result path
	resultPath := fmt.Sprintf("%s_resized_%dx%d.jpg", file.StoragePath, width, height)
	
	// Upload processed image
	metadata := map[string]string{
		"content-type": "image/jpeg",
		"source-file":  fmt.Sprintf("%d", file.ID),
	}
	
	if err := ps.storageProvider.Upload(ctx, resultPath, processed, metadata); err != nil {
		return "", err
	}
	
	return resultPath, nil
}

func (ps *ProcessingService) processImageCrop(ctx context.Context, reader io.ReadCloser, file *models.File, job *models.ProcessingJob) (string, error) {
	// Similar to resize but with crop operation
	// Implementation would be similar to processImageResize but with crop parameters
	return "", fmt.Errorf("image crop processing not implemented yet")
}

func (ps *ProcessingService) processImageConvert(ctx context.Context, reader io.ReadCloser, file *models.File, job *models.ProcessingJob) (string, error) {
	// Image format conversion
	// Implementation would be similar to processImageResize but with format conversion
	return "", fmt.Errorf("image convert processing not implemented yet")
}

func (ps *ProcessingService) processMetadataExtract(ctx context.Context, reader io.ReadCloser, file *models.File, job *models.ProcessingJob) (string, error) {
	metadata, err := ps.processor.ExtractMetadata(ctx, reader, file.MimeType)
	if err != nil {
		return "", err
	}
	
	// Update file metadata
	if file.Metadata == nil {
		file.Metadata = make(map[string]string)
	}
	
	for key, value := range metadata {
		file.Metadata[fmt.Sprintf("extracted_%s", key)] = fmt.Sprintf("%v", value)
	}
	
	// Update specific fields if available
	if width, ok := metadata["width"].(int); ok {
		file.Width = &width
	}
	if height, ok := metadata["height"].(int); ok {
		file.Height = &height
	}
	if duration, ok := metadata["duration"].(int); ok {
		file.Duration = &duration
	}
	if pageCount, ok := metadata["page_count"].(int); ok {
		file.PageCount = &pageCount
	}
	
	ps.repos.FileRepo.Update(ctx, file)
	
	return "", nil // No result file for metadata extraction
}

// Helper methods

func (ps *ProcessingService) isValidJobType(jobType models.ProcessingJobType, mimeType string) bool {
	switch jobType {
	case models.JobTypeVirusScan, models.JobTypeMetadataExtract:
		return true // These can be applied to any file type
		
	case models.JobTypeThumbnail, models.JobTypeImageResize, models.JobTypeImageCrop, models.JobTypeImageConvert:
		return processor.IsImageMimeType(mimeType)
		
	case models.JobTypePDFPreview:
		return processor.IsPDFMimeType(mimeType)
		
	case models.JobTypeVideoTranscode:
		return processor.IsVideoMimeType(mimeType)
		
	default:
		return false
	}
}

func (ps *ProcessingService) jobToResponse(job *models.ProcessingJob) *models.ProcessingJobResponse {
	return &models.ProcessingJobResponse{
		ID:          job.ID,
		FileID:      job.FileID,
		JobType:     job.JobType,
		Status:      job.Status,
		Parameters:  job.Parameters,
		ResultPath:  job.ResultPath,
		ErrorMsg:    job.ErrorMsg,
		StartedAt:   job.StartedAt,
		CompletedAt: job.CompletedAt,
		CreatedAt:   job.CreatedAt,
		UpdatedAt:   job.UpdatedAt,
	}
}