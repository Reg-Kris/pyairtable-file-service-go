package repositories

import (
	"context"
	"fmt"

	"github.com/pyairtable/file-service/internal/models"
	"gorm.io/gorm"
)

// TenantQuotaRepositoryInterface defines the interface for tenant quota repository operations
type TenantQuotaRepositoryInterface interface {
	Create(ctx context.Context, quota *models.TenantQuota) error
	GetByTenantID(ctx context.Context, tenantID string) (*models.TenantQuota, error)
	Update(ctx context.Context, quota *models.TenantQuota) error
	UpdateUsage(ctx context.Context, tenantID string, sizeDelta int64, countDelta int) error
	CheckQuota(ctx context.Context, tenantID string, additionalSize int64, additionalCount int) (bool, error)
	List(ctx context.Context, limit, offset int) ([]models.TenantQuota, int64, error)
	GetQuotaExceeded(ctx context.Context, limit int) ([]models.TenantQuota, error)
	ResetUsage(ctx context.Context, tenantID string) error
}

// TenantQuotaRepository implements TenantQuotaRepositoryInterface
type TenantQuotaRepository struct {
	db *gorm.DB
}

// NewTenantQuotaRepository creates a new tenant quota repository
func NewTenantQuotaRepository(db *gorm.DB) TenantQuotaRepositoryInterface {
	return &TenantQuotaRepository{db: db}
}

// Create creates a new tenant quota record
func (tqr *TenantQuotaRepository) Create(ctx context.Context, quota *models.TenantQuota) error {
	if err := tqr.db.WithContext(ctx).Create(quota).Error; err != nil {
		return fmt.Errorf("failed to create tenant quota: %w", err)
	}
	return nil
}

// GetByTenantID retrieves a tenant quota by tenant ID
func (tqr *TenantQuotaRepository) GetByTenantID(ctx context.Context, tenantID string) (*models.TenantQuota, error) {
	var quota models.TenantQuota
	err := tqr.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		First(&quota).Error
	
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("tenant quota not found for tenant %s", tenantID)
		}
		return nil, fmt.Errorf("failed to get tenant quota: %w", err)
	}
	
	return &quota, nil
}

// Update updates a tenant quota record
func (tqr *TenantQuotaRepository) Update(ctx context.Context, quota *models.TenantQuota) error {
	if err := tqr.db.WithContext(ctx).Save(quota).Error; err != nil {
		return fmt.Errorf("failed to update tenant quota: %w", err)
	}
	return nil
}

// UpdateUsage updates the storage and file count usage for a tenant
func (tqr *TenantQuotaRepository) UpdateUsage(ctx context.Context, tenantID string, sizeDelta int64, countDelta int) error {
	err := tqr.db.WithContext(ctx).
		Model(&models.TenantQuota{}).
		Where("tenant_id = ?", tenantID).
		Updates(map[string]interface{}{
			"storage_used":    gorm.Expr("storage_used + ?", sizeDelta),
			"file_count_used": gorm.Expr("file_count_used + ?", countDelta),
		}).Error
	
	if err != nil {
		return fmt.Errorf("failed to update tenant usage: %w", err)
	}
	
	return nil
}

// CheckQuota checks if a tenant can add additional storage and files without exceeding quotas
func (tqr *TenantQuotaRepository) CheckQuota(ctx context.Context, tenantID string, additionalSize int64, additionalCount int) (bool, error) {
	var quota models.TenantQuota
	err := tqr.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		First(&quota).Error
	
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			// No quota defined, assume allowed
			return true, nil
		}
		return false, fmt.Errorf("failed to get tenant quota: %w", err)
	}
	
	// Check storage quota
	if quota.StorageUsed+additionalSize > quota.StorageLimit {
		return false, nil
	}
	
	// Check file count quota
	if quota.FileCountUsed+additionalCount > quota.FileCountLimit {
		return false, nil
	}
	
	return true, nil
}

// List retrieves tenant quotas with pagination
func (tqr *TenantQuotaRepository) List(ctx context.Context, limit, offset int) ([]models.TenantQuota, int64, error) {
	var quotas []models.TenantQuota
	var total int64
	
	// Get total count
	if err := tqr.db.WithContext(ctx).Model(&models.TenantQuota{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count tenant quotas: %w", err)
	}
	
	// Get quotas with pagination
	err := tqr.db.WithContext(ctx).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&quotas).Error
	
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list tenant quotas: %w", err)
	}
	
	return quotas, total, nil
}

// GetQuotaExceeded retrieves tenants that have exceeded their quotas
func (tqr *TenantQuotaRepository) GetQuotaExceeded(ctx context.Context, limit int) ([]models.TenantQuota, error) {
	var quotas []models.TenantQuota
	
	err := tqr.db.WithContext(ctx).
		Where("storage_used > storage_limit OR file_count_used > file_count_limit").
		Limit(limit).
		Find(&quotas).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get quota exceeded tenants: %w", err)
	}
	
	return quotas, nil
}

// ResetUsage recalculates and resets the usage statistics for a tenant
func (tqr *TenantQuotaRepository) ResetUsage(ctx context.Context, tenantID string) error {
	// Calculate actual usage from files table
	var usage struct {
		TotalSize  int64
		TotalFiles int64
	}
	
	err := tqr.db.WithContext(ctx).
		Model(&models.File{}).
		Select("COALESCE(SUM(size), 0) as total_size, COUNT(*) as total_files").
		Where("tenant_id = ? AND status != ?", tenantID, models.FileStatusDeleted).
		Scan(&usage).Error
	
	if err != nil {
		return fmt.Errorf("failed to calculate actual usage: %w", err)
	}
	
	// Update the quota record with actual usage
	err = tqr.db.WithContext(ctx).
		Model(&models.TenantQuota{}).
		Where("tenant_id = ?", tenantID).
		Updates(map[string]interface{}{
			"storage_used":    usage.TotalSize,
			"file_count_used": usage.TotalFiles,
		}).Error
	
	if err != nil {
		return fmt.Errorf("failed to reset tenant usage: %w", err)
	}
	
	return nil
}