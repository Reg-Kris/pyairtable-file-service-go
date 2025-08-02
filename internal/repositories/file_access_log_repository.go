package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/pyairtable/file-service/internal/models"
	"gorm.io/gorm"
)

// FileAccessLogRepositoryInterface defines the interface for file access log repository operations
type FileAccessLogRepositoryInterface interface {
	Create(ctx context.Context, log *models.FileAccessLog) error
	GetByFileID(ctx context.Context, fileID uint, limit, offset int) ([]models.FileAccessLog, int64, error)
	GetByUserID(ctx context.Context, userID string, limit, offset int) ([]models.FileAccessLog, int64, error)
	GetAccessStats(ctx context.Context, fileID uint, days int) (AccessStats, error)
	CleanupOldLogs(ctx context.Context, olderThan time.Duration) error
	GetTopAccessedFiles(ctx context.Context, tenantID string, limit int, days int) ([]FileAccessStats, error)
	GetUserAccessStats(ctx context.Context, tenantID string, days int) ([]UserAccessStats, error)
}

// AccessStats represents access statistics for a file
type AccessStats struct {
	TotalAccess    int64     `json:"total_access"`
	UniqueUsers    int64     `json:"unique_users"`
	LastAccess     time.Time `json:"last_access"`
	DailyAccess    []DailyAccessCount `json:"daily_access"`
	ActionCounts   map[string]int64   `json:"action_counts"`
}

// DailyAccessCount represents daily access counts
type DailyAccessCount struct {
	Date  time.Time `json:"date"`
	Count int64     `json:"count"`
}

// FileAccessStats represents access statistics for a file
type FileAccessStats struct {
	FileID       uint   `json:"file_id"`
	Filename     string `json:"filename"`
	AccessCount  int64  `json:"access_count"`
	UniqueUsers  int64  `json:"unique_users"`
	LastAccess   time.Time `json:"last_access"`
}

// UserAccessStats represents access statistics for a user
type UserAccessStats struct {
	UserID      string `json:"user_id"`
	AccessCount int64  `json:"access_count"`
	FilesCount  int64  `json:"files_count"`
	LastAccess  time.Time `json:"last_access"`
}

// FileAccessLogRepository implements FileAccessLogRepositoryInterface
type FileAccessLogRepository struct {
	db *gorm.DB
}

// NewFileAccessLogRepository creates a new file access log repository
func NewFileAccessLogRepository(db *gorm.DB) FileAccessLogRepositoryInterface {
	return &FileAccessLogRepository{db: db}
}

// Create creates a new file access log entry
func (falr *FileAccessLogRepository) Create(ctx context.Context, log *models.FileAccessLog) error {
	if err := falr.db.WithContext(ctx).Create(log).Error; err != nil {
		return fmt.Errorf("failed to create file access log: %w", err)
	}
	return nil
}

// GetByFileID retrieves access logs for a specific file
func (falr *FileAccessLogRepository) GetByFileID(ctx context.Context, fileID uint, limit, offset int) ([]models.FileAccessLog, int64, error) {
	var logs []models.FileAccessLog
	var total int64
	
	query := falr.db.WithContext(ctx).Model(&models.FileAccessLog{}).
		Where("file_id = ?", fileID)
	
	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count access logs: %w", err)
	}
	
	// Get logs with pagination
	err := query.
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&logs).Error
	
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get access logs by file ID: %w", err)
	}
	
	return logs, total, nil
}

// GetByUserID retrieves access logs for a specific user
func (falr *FileAccessLogRepository) GetByUserID(ctx context.Context, userID string, limit, offset int) ([]models.FileAccessLog, int64, error) {
	var logs []models.FileAccessLog
	var total int64
	
	query := falr.db.WithContext(ctx).Model(&models.FileAccessLog{}).
		Where("user_id = ?", userID)
	
	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count access logs: %w", err)
	}
	
	// Get logs with pagination
	err := query.
		Preload("File").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&logs).Error
	
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get access logs by user ID: %w", err)
	}
	
	return logs, total, nil
}

// GetAccessStats returns access statistics for a file
func (falr *FileAccessLogRepository) GetAccessStats(ctx context.Context, fileID uint, days int) (AccessStats, error) {
	var stats AccessStats
	
	since := time.Now().AddDate(0, 0, -days)
	
	// Get total access count
	err := falr.db.WithContext(ctx).
		Model(&models.FileAccessLog{}).
		Where("file_id = ? AND created_at >= ?", fileID, since).
		Count(&stats.TotalAccess).Error
	
	if err != nil {
		return stats, fmt.Errorf("failed to get total access count: %w", err)
	}
	
	// Get unique users count
	err = falr.db.WithContext(ctx).
		Model(&models.FileAccessLog{}).
		Where("file_id = ? AND created_at >= ?", fileID, since).
		Distinct("user_id").
		Count(&stats.UniqueUsers).Error
	
	if err != nil {
		return stats, fmt.Errorf("failed to get unique users count: %w", err)
	}
	
	// Get last access time
	var lastLog models.FileAccessLog
	err = falr.db.WithContext(ctx).
		Where("file_id = ?", fileID).
		Order("created_at DESC").
		First(&lastLog).Error
	
	if err == nil {
		stats.LastAccess = lastLog.CreatedAt
	}
	
	// Get action counts
	var actionCounts []struct {
		Action string
		Count  int64
	}
	
	err = falr.db.WithContext(ctx).
		Model(&models.FileAccessLog{}).
		Select("action, COUNT(*) as count").
		Where("file_id = ? AND created_at >= ?", fileID, since).
		Group("action").
		Scan(&actionCounts).Error
	
	if err == nil {
		stats.ActionCounts = make(map[string]int64)
		for _, ac := range actionCounts {
			stats.ActionCounts[ac.Action] = ac.Count
		}
	}
	
	// Get daily access counts
	var dailyCounts []struct {
		Date  time.Time
		Count int64
	}
	
	err = falr.db.WithContext(ctx).
		Model(&models.FileAccessLog{}).
		Select("DATE(created_at) as date, COUNT(*) as count").
		Where("file_id = ? AND created_at >= ?", fileID, since).
		Group("DATE(created_at)").
		Order("date").
		Scan(&dailyCounts).Error
	
	if err == nil {
		for _, dc := range dailyCounts {
			stats.DailyAccess = append(stats.DailyAccess, DailyAccessCount{
				Date:  dc.Date,
				Count: dc.Count,
			})
		}
	}
	
	return stats, nil
}

// CleanupOldLogs removes old access logs
func (falr *FileAccessLogRepository) CleanupOldLogs(ctx context.Context, olderThan time.Duration) error {
	cutoff := time.Now().Add(-olderThan)
	
	err := falr.db.WithContext(ctx).
		Where("created_at < ?", cutoff).
		Delete(&models.FileAccessLog{}).Error
	
	if err != nil {
		return fmt.Errorf("failed to cleanup old access logs: %w", err)
	}
	
	return nil
}

// GetTopAccessedFiles returns the most accessed files for a tenant
func (falr *FileAccessLogRepository) GetTopAccessedFiles(ctx context.Context, tenantID string, limit int, days int) ([]FileAccessStats, error) {
	since := time.Now().AddDate(0, 0, -days)
	
	var stats []FileAccessStats
	
	err := falr.db.WithContext(ctx).
		Table("file_access_logs").
		Select(`
			files.id as file_id,
			files.filename,
			COUNT(*) as access_count,
			COUNT(DISTINCT file_access_logs.user_id) as unique_users,
			MAX(file_access_logs.created_at) as last_access
		`).
		Joins("JOIN files ON file_access_logs.file_id = files.id").
		Where("files.tenant_id = ? AND file_access_logs.created_at >= ?", tenantID, since).
		Group("files.id, files.filename").
		Order("access_count DESC").
		Limit(limit).
		Scan(&stats).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get top accessed files: %w", err)
	}
	
	return stats, nil
}

// GetUserAccessStats returns access statistics by user for a tenant
func (falr *FileAccessLogRepository) GetUserAccessStats(ctx context.Context, tenantID string, days int) ([]UserAccessStats, error) {
	since := time.Now().AddDate(0, 0, -days)
	
	var stats []UserAccessStats
	
	err := falr.db.WithContext(ctx).
		Table("file_access_logs").
		Select(`
			file_access_logs.user_id,
			COUNT(*) as access_count,
			COUNT(DISTINCT file_access_logs.file_id) as files_count,
			MAX(file_access_logs.created_at) as last_access
		`).
		Joins("JOIN files ON file_access_logs.file_id = files.id").
		Where("files.tenant_id = ? AND file_access_logs.created_at >= ?", tenantID, since).
		Group("file_access_logs.user_id").
		Order("access_count DESC").
		Scan(&stats).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get user access stats: %w", err)
	}
	
	return stats, nil
}