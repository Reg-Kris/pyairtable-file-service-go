package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/pyairtable/file-service/internal/models"
	"gorm.io/gorm"
)

// FileRepositoryInterface defines the interface for file repository operations
type FileRepositoryInterface interface {
	Create(ctx context.Context, file *models.File) error
	GetByID(ctx context.Context, id uint) (*models.File, error)
	GetByHash(ctx context.Context, hash string) (*models.File, error)
	GetByTenantAndUser(ctx context.Context, tenantID, userID string, limit, offset int) ([]models.File, int64, error)
	Update(ctx context.Context, file *models.File) error
	Delete(ctx context.Context, id uint) error
	List(ctx context.Context, filters FileFilters, limit, offset int) ([]models.File, int64, error)
	GetStorageUsageByTenant(ctx context.Context, tenantID string) (int64, int64, error)
	UpdateAccessTime(ctx context.Context, id uint) error
	GetExpiredFiles(ctx context.Context, limit int) ([]models.File, error)
	BulkUpdateStatus(ctx context.Context, ids []uint, status models.FileStatus) error
}

// FileFilters defines filters for file queries
type FileFilters struct {
	TenantID     string
	UserID       string
	MimeType     string
	Status       models.FileStatus
	Tags         []string
	CreatedAfter *time.Time
	CreatedBefore *time.Time
	MinSize      *int64
	MaxSize      *int64
	IsPublic     *bool
	StorageType  *models.StorageType
}

// FileRepository implements FileRepositoryInterface
type FileRepository struct {
	db *gorm.DB
}

// NewFileRepository creates a new file repository
func NewFileRepository(db *gorm.DB) FileRepositoryInterface {
	return &FileRepository{db: db}
}

// Create creates a new file record
func (fr *FileRepository) Create(ctx context.Context, file *models.File) error {
	if err := fr.db.WithContext(ctx).Create(file).Error; err != nil {
		return fmt.Errorf("failed to create file record: %w", err)
	}
	return nil
}

// GetByID retrieves a file by ID
func (fr *FileRepository) GetByID(ctx context.Context, id uint) (*models.File, error) {
	var file models.File
	err := fr.db.WithContext(ctx).
		Preload("Tags").
		Preload("ProcessingJobs").
		First(&file, id).Error
	
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("file not found with id %d", id)
		}
		return nil, fmt.Errorf("failed to get file by id: %w", err)
	}
	
	return &file, nil
}

// GetByHash retrieves a file by hash for deduplication
func (fr *FileRepository) GetByHash(ctx context.Context, hash string) (*models.File, error) {
	var file models.File
	err := fr.db.WithContext(ctx).
		Where("hash = ?", hash).
		First(&file).Error
	
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // Return nil for not found to indicate no duplicate
		}
		return nil, fmt.Errorf("failed to get file by hash: %w", err)
	}
	
	return &file, nil
}

// GetByTenantAndUser retrieves files for a specific tenant and user
func (fr *FileRepository) GetByTenantAndUser(ctx context.Context, tenantID, userID string, limit, offset int) ([]models.File, int64, error) {
	var files []models.File
	var total int64
	
	query := fr.db.WithContext(ctx).Model(&models.File{}).
		Where("tenant_id = ? AND user_id = ?", tenantID, userID)
	
	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count files: %w", err)
	}
	
	// Get files with pagination
	err := query.
		Preload("Tags").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&files).Error
	
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get files by tenant and user: %w", err)
	}
	
	return files, total, nil
}

// Update updates a file record
func (fr *FileRepository) Update(ctx context.Context, file *models.File) error {
	if err := fr.db.WithContext(ctx).Save(file).Error; err != nil {
		return fmt.Errorf("failed to update file record: %w", err)
	}
	return nil
}

// Delete soft deletes a file record
func (fr *FileRepository) Delete(ctx context.Context, id uint) error {
	if err := fr.db.WithContext(ctx).Delete(&models.File{}, id).Error; err != nil {
		return fmt.Errorf("failed to delete file record: %w", err)
	}
	return nil
}

// List retrieves files with filters and pagination
func (fr *FileRepository) List(ctx context.Context, filters FileFilters, limit, offset int) ([]models.File, int64, error) {
	var files []models.File
	var total int64
	
	query := fr.db.WithContext(ctx).Model(&models.File{})
	
	// Apply filters
	if filters.TenantID != "" {
		query = query.Where("tenant_id = ?", filters.TenantID)
	}
	
	if filters.UserID != "" {
		query = query.Where("user_id = ?", filters.UserID)
	}
	
	if filters.MimeType != "" {
		query = query.Where("mime_type = ?", filters.MimeType)
	}
	
	if filters.Status != "" {
		query = query.Where("status = ?", filters.Status)
	}
	
	if filters.CreatedAfter != nil {
		query = query.Where("created_at >= ?", filters.CreatedAfter)
	}
	
	if filters.CreatedBefore != nil {
		query = query.Where("created_at <= ?", filters.CreatedBefore)
	}
	
	if filters.MinSize != nil {
		query = query.Where("size >= ?", *filters.MinSize)
	}
	
	if filters.MaxSize != nil {
		query = query.Where("size <= ?", *filters.MaxSize)
	}
	
	if filters.IsPublic != nil {
		query = query.Where("is_public = ?", *filters.IsPublic)
	}
	
	if filters.StorageType != nil {
		query = query.Where("storage_type = ?", *filters.StorageType)
	}
	
	// Filter by tags if specified
	if len(filters.Tags) > 0 {
		query = query.Joins("JOIN file_tags ON files.id = file_tags.file_id").
			Where("file_tags.tag IN ?", filters.Tags).
			Group("files.id").
			Having("COUNT(DISTINCT file_tags.tag) = ?", len(filters.Tags))
	}
	
	// Get total count
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count files: %w", err)
	}
	
	// Get files with pagination
	err := query.
		Preload("Tags").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&files).Error
	
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list files: %w", err)
	}
	
	return files, total, nil
}

// GetStorageUsageByTenant returns storage usage statistics for a tenant
func (fr *FileRepository) GetStorageUsageByTenant(ctx context.Context, tenantID string) (int64, int64, error) {
	var result struct {
		TotalSize  int64
		TotalFiles int64
	}
	
	err := fr.db.WithContext(ctx).
		Model(&models.File{}).
		Select("COALESCE(SUM(size), 0) as total_size, COUNT(*) as total_files").
		Where("tenant_id = ? AND status != ?", tenantID, models.FileStatusDeleted).
		Scan(&result).Error
	
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get storage usage: %w", err)
	}
	
	return result.TotalSize, result.TotalFiles, nil
}

// UpdateAccessTime updates the last accessed time for a file
func (fr *FileRepository) UpdateAccessTime(ctx context.Context, id uint) error {
	now := time.Now()
	err := fr.db.WithContext(ctx).
		Model(&models.File{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_accessed_at": &now,
			"download_count":   gorm.Expr("download_count + 1"),
		}).Error
	
	if err != nil {
		return fmt.Errorf("failed to update access time: %w", err)
	}
	
	return nil
}

// GetExpiredFiles returns files that have expired
func (fr *FileRepository) GetExpiredFiles(ctx context.Context, limit int) ([]models.File, error) {
	var files []models.File
	
	err := fr.db.WithContext(ctx).
		Where("expires_at IS NOT NULL AND expires_at < ?", time.Now()).
		Where("status != ?", models.FileStatusDeleted).
		Limit(limit).
		Find(&files).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get expired files: %w", err)
	}
	
	return files, nil
}

// BulkUpdateStatus updates the status of multiple files
func (fr *FileRepository) BulkUpdateStatus(ctx context.Context, ids []uint, status models.FileStatus) error {
	if len(ids) == 0 {
		return nil
	}
	
	err := fr.db.WithContext(ctx).
		Model(&models.File{}).
		Where("id IN ?", ids).
		Update("status", status).Error
	
	if err != nil {
		return fmt.Errorf("failed to bulk update file status: %w", err)
	}
	
	return nil
}