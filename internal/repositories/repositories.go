package repositories

import (
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Repositories struct {
	FileRepo           FileRepositoryInterface
	ProcessingJobRepo  ProcessingJobRepositoryInterface
	TenantQuotaRepo    TenantQuotaRepositoryInterface
	UploadSessionRepo  UploadSessionRepositoryInterface
	FileAccessLogRepo  FileAccessLogRepositoryInterface
	
	db    *gorm.DB
	redis *redis.Client
}

func New(db *gorm.DB, redis *redis.Client) *Repositories {
	return &Repositories{
		db:    db,
		redis: redis,
		FileRepo:           NewFileRepository(db),
		ProcessingJobRepo:  NewProcessingJobRepository(db),
		TenantQuotaRepo:    NewTenantQuotaRepository(db),
		UploadSessionRepo:  NewUploadSessionRepository(db, redis),
		FileAccessLogRepo:  NewFileAccessLogRepository(db),
	}
}