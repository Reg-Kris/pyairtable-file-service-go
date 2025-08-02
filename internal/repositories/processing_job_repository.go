package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/pyairtable/file-service/internal/models"
	"gorm.io/gorm"
)

// ProcessingJobRepositoryInterface defines the interface for processing job repository operations
type ProcessingJobRepositoryInterface interface {
	Create(ctx context.Context, job *models.ProcessingJob) error
	GetByID(ctx context.Context, id uint) (*models.ProcessingJob, error)
	GetByFileID(ctx context.Context, fileID uint) ([]models.ProcessingJob, error)
	Update(ctx context.Context, job *models.ProcessingJob) error
	GetPendingJobs(ctx context.Context, limit int) ([]models.ProcessingJob, error)
	GetRunningJobs(ctx context.Context, limit int) ([]models.ProcessingJob, error)
	MarkJobStarted(ctx context.Context, id uint) error
	MarkJobCompleted(ctx context.Context, id uint, resultPath string) error
	MarkJobFailed(ctx context.Context, id uint, errorMsg string) error
	CleanupOldJobs(ctx context.Context, olderThan time.Duration) error
	GetJobStats(ctx context.Context, tenantID string) (JobStats, error)
}

// JobStats represents statistics about processing jobs
type JobStats struct {
	TotalJobs      int64 `json:"total_jobs"`
	PendingJobs    int64 `json:"pending_jobs"`
	RunningJobs    int64 `json:"running_jobs"`
	CompletedJobs  int64 `json:"completed_jobs"`
	FailedJobs     int64 `json:"failed_jobs"`
	AverageTime    int64 `json:"average_processing_time_ms"`
}

// ProcessingJobRepository implements ProcessingJobRepositoryInterface
type ProcessingJobRepository struct {
	db *gorm.DB
}

// NewProcessingJobRepository creates a new processing job repository
func NewProcessingJobRepository(db *gorm.DB) ProcessingJobRepositoryInterface {
	return &ProcessingJobRepository{db: db}
}

// Create creates a new processing job record
func (pjr *ProcessingJobRepository) Create(ctx context.Context, job *models.ProcessingJob) error {
	if err := pjr.db.WithContext(ctx).Create(job).Error; err != nil {
		return fmt.Errorf("failed to create processing job: %w", err)
	}
	return nil
}

// GetByID retrieves a processing job by ID
func (pjr *ProcessingJobRepository) GetByID(ctx context.Context, id uint) (*models.ProcessingJob, error) {
	var job models.ProcessingJob
	err := pjr.db.WithContext(ctx).
		Preload("File").
		First(&job, id).Error
	
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("processing job not found with id %d", id)
		}
		return nil, fmt.Errorf("failed to get processing job by id: %w", err)
	}
	
	return &job, nil
}

// GetByFileID retrieves all processing jobs for a specific file
func (pjr *ProcessingJobRepository) GetByFileID(ctx context.Context, fileID uint) ([]models.ProcessingJob, error) {
	var jobs []models.ProcessingJob
	err := pjr.db.WithContext(ctx).
		Where("file_id = ?", fileID).
		Order("created_at DESC").
		Find(&jobs).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get processing jobs by file id: %w", err)
	}
	
	return jobs, nil
}

// Update updates a processing job record
func (pjr *ProcessingJobRepository) Update(ctx context.Context, job *models.ProcessingJob) error {
	if err := pjr.db.WithContext(ctx).Save(job).Error; err != nil {
		return fmt.Errorf("failed to update processing job: %w", err)
	}
	return nil
}

// GetPendingJobs retrieves pending processing jobs
func (pjr *ProcessingJobRepository) GetPendingJobs(ctx context.Context, limit int) ([]models.ProcessingJob, error) {
	var jobs []models.ProcessingJob
	err := pjr.db.WithContext(ctx).
		Preload("File").
		Where("status = ?", models.JobStatusPending).
		Order("created_at ASC").
		Limit(limit).
		Find(&jobs).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get pending jobs: %w", err)
	}
	
	return jobs, nil
}

// GetRunningJobs retrieves currently running processing jobs
func (pjr *ProcessingJobRepository) GetRunningJobs(ctx context.Context, limit int) ([]models.ProcessingJob, error) {
	var jobs []models.ProcessingJob
	err := pjr.db.WithContext(ctx).
		Preload("File").
		Where("status = ?", models.JobStatusRunning).
		Order("started_at ASC").
		Limit(limit).
		Find(&jobs).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get running jobs: %w", err)
	}
	
	return jobs, nil
}

// MarkJobStarted marks a job as started
func (pjr *ProcessingJobRepository) MarkJobStarted(ctx context.Context, id uint) error {
	now := time.Now()
	err := pjr.db.WithContext(ctx).
		Model(&models.ProcessingJob{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":     models.JobStatusRunning,
			"started_at": &now,
		}).Error
	
	if err != nil {
		return fmt.Errorf("failed to mark job as started: %w", err)
	}
	
	return nil
}

// MarkJobCompleted marks a job as completed
func (pjr *ProcessingJobRepository) MarkJobCompleted(ctx context.Context, id uint, resultPath string) error {
	now := time.Now()
	err := pjr.db.WithContext(ctx).
		Model(&models.ProcessingJob{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":       models.JobStatusCompleted,
			"completed_at": &now,
			"result_path":  resultPath,
		}).Error
	
	if err != nil {
		return fmt.Errorf("failed to mark job as completed: %w", err)
	}
	
	return nil
}

// MarkJobFailed marks a job as failed
func (pjr *ProcessingJobRepository) MarkJobFailed(ctx context.Context, id uint, errorMsg string) error {
	now := time.Now()
	err := pjr.db.WithContext(ctx).
		Model(&models.ProcessingJob{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":       models.JobStatusFailed,
			"completed_at": &now,
			"error_msg":    errorMsg,
		}).Error
	
	if err != nil {
		return fmt.Errorf("failed to mark job as failed: %w", err)
	}
	
	return nil
}

// CleanupOldJobs removes old completed or failed jobs
func (pjr *ProcessingJobRepository) CleanupOldJobs(ctx context.Context, olderThan time.Duration) error {
	cutoff := time.Now().Add(-olderThan)
	
	err := pjr.db.WithContext(ctx).
		Where("status IN ? AND completed_at < ?", 
			[]models.JobStatus{models.JobStatusCompleted, models.JobStatusFailed}, 
			cutoff).
		Delete(&models.ProcessingJob{}).Error
	
	if err != nil {
		return fmt.Errorf("failed to cleanup old jobs: %w", err)
	}
	
	return nil
}

// GetJobStats returns statistics about processing jobs for a tenant
func (pjr *ProcessingJobRepository) GetJobStats(ctx context.Context, tenantID string) (JobStats, error) {
	var stats JobStats
	
	// Get job counts by status
	var statusCounts []struct {
		Status models.JobStatus
		Count  int64
	}
	
	err := pjr.db.WithContext(ctx).
		Model(&models.ProcessingJob{}).
		Select("status, COUNT(*) as count").
		Joins("JOIN files ON processing_jobs.file_id = files.id").
		Where("files.tenant_id = ?", tenantID).
		Group("status").
		Scan(&statusCounts).Error
	
	if err != nil {
		return stats, fmt.Errorf("failed to get job status counts: %w", err)
	}
	
	// Process status counts
	for _, sc := range statusCounts {
		stats.TotalJobs += sc.Count
		switch sc.Status {
		case models.JobStatusPending:
			stats.PendingJobs = sc.Count
		case models.JobStatusRunning:
			stats.RunningJobs = sc.Count
		case models.JobStatusCompleted:
			stats.CompletedJobs = sc.Count
		case models.JobStatusFailed:
			stats.FailedJobs = sc.Count
		}
	}
	
	// Get average processing time for completed jobs
	var avgTime struct {
		AverageTimeMs float64
	}
	
	err = pjr.db.WithContext(ctx).
		Model(&models.ProcessingJob{}).
		Select("AVG(EXTRACT(EPOCH FROM (completed_at - started_at)) * 1000) as average_time_ms").
		Joins("JOIN files ON processing_jobs.file_id = files.id").
		Where("files.tenant_id = ? AND processing_jobs.status = ? AND processing_jobs.started_at IS NOT NULL AND processing_jobs.completed_at IS NOT NULL", 
			tenantID, models.JobStatusCompleted).
		Scan(&avgTime).Error
	
	if err == nil {
		stats.AverageTime = int64(avgTime.AverageTimeMs)
	}
	
	return stats, nil
}