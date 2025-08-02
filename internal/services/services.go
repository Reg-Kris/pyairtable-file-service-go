package services

import (
	"context"
	"log/slog"

	"github.com/pyairtable/file-service/internal/config"
	"github.com/pyairtable/file-service/internal/repositories"
	"github.com/pyairtable/file-service/pkg/processor"
	"github.com/pyairtable/file-service/pkg/storage"
)

type Services struct {
	FileService           FileServiceInterface
	ProcessingService     ProcessingServiceInterface
	QuotaService          QuotaServiceInterface
	UploadService         UploadServiceInterface
	DownloadService       DownloadServiceInterface
	
	config          *config.Config
	logger          *slog.Logger
	repos           *repositories.Repositories
	storageProvider storage.StorageProvider
	processor       processor.FileProcessor
}

func New(repos *repositories.Repositories, config *config.Config, logger *slog.Logger) (*Services, error) {
	// Initialize storage provider
	storageProvider, err := storage.NewStorageProvider(context.Background(), config.Storage)
	if err != nil {
		return nil, err
	}
	
	// Initialize file processor
	fileProcessor := processor.NewDefaultProcessor(config.Processing.MaxFileSize)
	
	services := &Services{
		config:          config,
		logger:          logger,
		repos:           repos,
		storageProvider: storageProvider,
		processor:       fileProcessor,
	}
	
	// Initialize services
	services.FileService = NewFileService(repos, storageProvider, fileProcessor, config, logger)
	services.ProcessingService = NewProcessingService(repos, storageProvider, fileProcessor, config, logger)
	services.QuotaService = NewQuotaService(repos, config, logger)
	services.UploadService = NewUploadService(repos, storageProvider, config, logger)
	services.DownloadService = NewDownloadService(repos, storageProvider, config, logger)
	
	return services, nil
}