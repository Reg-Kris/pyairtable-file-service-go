package services

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/pyairtable/file-service/internal/config"
	"github.com/pyairtable/file-service/internal/models"
	"github.com/pyairtable/file-service/internal/repositories"
)

// QuotaServiceInterface defines the interface for quota management operations
type QuotaServiceInterface interface {
	GetTenantQuota(ctx context.Context, tenantID string) (*models.TenantQuotaResponse, error)
	SetTenantQuota(ctx context.Context, tenantID string, storageLimit int64, fileCountLimit int) error
	CheckQuota(ctx context.Context, tenantID string, additionalSize int64, additionalCount int) (bool, error)
	UpdateUsage(ctx context.Context, tenantID string, sizeDelta int64, countDelta int) error
	RecalculateUsage(ctx context.Context, tenantID string) error
	GetQuotaExceededTenants(ctx context.Context) ([]models.TenantQuotaResponse, error)
}

// QuotaService implements QuotaServiceInterface
type QuotaService struct {
	repos  *repositories.Repositories
	config *config.Config
	logger *slog.Logger
}

// NewQuotaService creates a new quota service
func NewQuotaService(
	repos *repositories.Repositories,
	config *config.Config,
	logger *slog.Logger,
) QuotaServiceInterface {
	return &QuotaService{
		repos:  repos,
		config: config,
		logger: logger,
	}
}

// GetTenantQuota retrieves quota information for a tenant
func (qs *QuotaService) GetTenantQuota(ctx context.Context, tenantID string) (*models.TenantQuotaResponse, error) {
	quota, err := qs.repos.TenantQuotaRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		// If quota doesn't exist, create default quota
		if err.Error() == fmt.Sprintf("tenant quota not found for tenant %s", tenantID) {
			defaultQuota := &models.TenantQuota{
				TenantID:       tenantID,
				StorageLimit:   10 * 1024 * 1024 * 1024, // 10GB default
				StorageUsed:    0,
				FileCountLimit: 10000, // 10k files default
				FileCountUsed:  0,
			}
			
			if createErr := qs.repos.TenantQuotaRepo.Create(ctx, defaultQuota); createErr != nil {
				return nil, fmt.Errorf("failed to create default quota: %w", createErr)
			}
			
			quota = defaultQuota
		} else {
			return nil, err
		}
	}
	
	// Calculate percentages
	storagePercent := float64(0)
	if quota.StorageLimit > 0 {
		storagePercent = float64(quota.StorageUsed) / float64(quota.StorageLimit) * 100
	}
	
	fileCountPercent := float64(0)
	if quota.FileCountLimit > 0 {
		fileCountPercent = float64(quota.FileCountUsed) / float64(quota.FileCountLimit) * 100
	}
	
	return &models.TenantQuotaResponse{
		TenantID:         quota.TenantID,
		StorageLimit:     quota.StorageLimit,
		StorageUsed:      quota.StorageUsed,
		StoragePercent:   storagePercent,
		FileCountLimit:   quota.FileCountLimit,
		FileCountUsed:    quota.FileCountUsed,
		FileCountPercent: fileCountPercent,
	}, nil
}

// SetTenantQuota sets or updates quota limits for a tenant
func (qs *QuotaService) SetTenantQuota(ctx context.Context, tenantID string, storageLimit int64, fileCountLimit int) error {
	quota, err := qs.repos.TenantQuotaRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		// Create new quota if it doesn't exist
		if err.Error() == fmt.Sprintf("tenant quota not found for tenant %s", tenantID) {
			newQuota := &models.TenantQuota{
				TenantID:       tenantID,
				StorageLimit:   storageLimit,
				StorageUsed:    0,
				FileCountLimit: fileCountLimit,
				FileCountUsed:  0,
			}
			
			if createErr := qs.repos.TenantQuotaRepo.Create(ctx, newQuota); createErr != nil {
				return fmt.Errorf("failed to create quota: %w", createErr)
			}
			
			qs.logger.Info("Created new tenant quota", 
				"tenant_id", tenantID,
				"storage_limit", storageLimit,
				"file_count_limit", fileCountLimit)
			
			return nil
		}
		return err
	}
	
	// Update existing quota
	quota.StorageLimit = storageLimit
	quota.FileCountLimit = fileCountLimit
	
	if err := qs.repos.TenantQuotaRepo.Update(ctx, quota); err != nil {
		return fmt.Errorf("failed to update quota: %w", err)
	}
	
	qs.logger.Info("Updated tenant quota", 
		"tenant_id", tenantID,
		"storage_limit", storageLimit,
		"file_count_limit", fileCountLimit)
	
	return nil
}

// CheckQuota checks if a tenant can add additional storage and files
func (qs *QuotaService) CheckQuota(ctx context.Context, tenantID string, additionalSize int64, additionalCount int) (bool, error) {
	allowed, err := qs.repos.TenantQuotaRepo.CheckQuota(ctx, tenantID, additionalSize, additionalCount)
	if err != nil {
		return false, err
	}
	
	if !allowed {
		qs.logger.Warn("Quota exceeded", 
			"tenant_id", tenantID,
			"additional_size", additionalSize,
			"additional_count", additionalCount)
	}
	
	return allowed, nil
}

// UpdateUsage updates the storage and file count usage for a tenant
func (qs *QuotaService) UpdateUsage(ctx context.Context, tenantID string, sizeDelta int64, countDelta int) error {
	if err := qs.repos.TenantQuotaRepo.UpdateUsage(ctx, tenantID, sizeDelta, countDelta); err != nil {
		return fmt.Errorf("failed to update usage: %w", err)
	}
	
	qs.logger.Debug("Updated tenant usage", 
		"tenant_id", tenantID,
		"size_delta", sizeDelta,
		"count_delta", countDelta)
	
	return nil
}

// RecalculateUsage recalculates the actual usage for a tenant
func (qs *QuotaService) RecalculateUsage(ctx context.Context, tenantID string) error {
	if err := qs.repos.TenantQuotaRepo.ResetUsage(ctx, tenantID); err != nil {
		return fmt.Errorf("failed to recalculate usage: %w", err)
	}
	
	qs.logger.Info("Recalculated usage for tenant", "tenant_id", tenantID)
	
	return nil
}

// GetQuotaExceededTenants returns tenants that have exceeded their quotas
func (qs *QuotaService) GetQuotaExceededTenants(ctx context.Context) ([]models.TenantQuotaResponse, error) {
	quotas, err := qs.repos.TenantQuotaRepo.GetQuotaExceeded(ctx, 100) // Limit to 100
	if err != nil {
		return nil, err
	}
	
	responses := make([]models.TenantQuotaResponse, len(quotas))
	for i, quota := range quotas {
		storagePercent := float64(0)
		if quota.StorageLimit > 0 {
			storagePercent = float64(quota.StorageUsed) / float64(quota.StorageLimit) * 100
		}
		
		fileCountPercent := float64(0)
		if quota.FileCountLimit > 0 {
			fileCountPercent = float64(quota.FileCountUsed) / float64(quota.FileCountLimit) * 100
		}
		
		responses[i] = models.TenantQuotaResponse{
			TenantID:         quota.TenantID,
			StorageLimit:     quota.StorageLimit,
			StorageUsed:      quota.StorageUsed,
			StoragePercent:   storagePercent,
			FileCountLimit:   quota.FileCountLimit,
			FileCountUsed:    quota.FileCountUsed,
			FileCountPercent: fileCountPercent,
		}
	}
	
	return responses, nil
}