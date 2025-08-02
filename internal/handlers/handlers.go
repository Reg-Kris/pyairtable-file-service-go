package handlers

import (
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/pyairtable/file-service/internal/models"
	"github.com/pyairtable/file-service/internal/services"
)

type Handlers struct {
	services *services.Services
	logger   *slog.Logger
}

func New(services *services.Services, logger *slog.Logger) *Handlers {
	return &Handlers{
		services: services,
		logger:   logger,
	}
}

// SetupRoutes configures all the routes for the file service
func (h *Handlers) SetupRoutes(app *fiber.App) {
	// Health check
	app.Get("/health", h.Ping)
	
	// File operations
	files := app.Group("/files")
	
	// Upload endpoints
	files.Post("/upload", h.UploadFile)
	files.Post("/upload-url", h.GeneratePresignedURL)
	
	// Chunked upload endpoints
	files.Post("/upload/init", h.InitiateChunkedUpload)
	files.Get("/upload/:sessionId/status", h.GetChunkedUploadStatus)
	files.Post("/upload/:sessionId/complete", h.CompleteChunkedUpload)
	files.Delete("/upload/:sessionId", h.AbortChunkedUpload)
	files.Post("/upload/chunk/:sessionId", h.UploadChunk)
	
	// File management endpoints
	files.Get("/", h.ListFiles)
	files.Get("/:id", h.GetFile)
	files.Put("/:id", h.UpdateFile)
	files.Delete("/:id", h.DeleteFile)
	files.Get("/:id/download", h.DownloadFile)
	files.Get("/:id/thumbnail", h.GetThumbnail)
	
	// Processing endpoints
	files.Post("/:id/process", h.ProcessFile)
	files.Get("/:id/jobs", h.GetFileProcessingJobs)
	
	// Statistics endpoints
	files.Get("/stats/tenant/:tenantId", h.GetFileStats)
	
	// Quota management
	quota := app.Group("/quota")
	quota.Get("/:tenantId", h.GetTenantQuota)
	quota.Put("/:tenantId", h.SetTenantQuota)
	quota.Get("/exceeded", h.GetQuotaExceeded)
}

// Ping handles health check requests
func (h *Handlers) Ping(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":    "ok",
		"service":   "file-service",
		"timestamp": time.Now(),
	})
}

// UploadFile handles multipart file upload
func (h *Handlers) UploadFile(c fiber.Ctx) error {
	var req models.UploadFileRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid request body",
		})
	}
	
	// Get uploaded file
	file, err := c.FormFile("file")
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "No file uploaded",
		})
	}
	
	// Open file
	src, err := file.Open()
	if err != nil {
		return c.Status(500).JSON(models.ErrorResponse{
			Error: "Failed to open uploaded file",
		})
	}
	defer src.Close()
	
	// Set defaults from form data if not in JSON
	if req.TenantID == "" {
		req.TenantID = c.FormValue("tenant_id")
	}
	if req.UserID == "" {
		req.UserID = c.FormValue("user_id")
	}
	if req.Filename == "" {
		req.Filename = c.FormValue("filename", file.Filename)
	}
	
	// Upload file
	response, err := h.services.FileService.UploadFile(c.Context(), req, src, file)
	if err != nil {
		h.logger.Error("Failed to upload file", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.Status(201).JSON(response)
}

// GeneratePresignedURL generates a presigned URL for direct upload
func (h *Handlers) GeneratePresignedURL(c fiber.Ctx) error {
	var req models.GeneratePresignedURLRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid request body",
		})
	}
	
	response, err := h.services.UploadService.GeneratePresignedURL(c.Context(), req)
	if err != nil {
		h.logger.Error("Failed to generate presigned URL", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// InitiateChunkedUpload starts a chunked upload session
func (h *Handlers) InitiateChunkedUpload(c fiber.Ctx) error {
	var req models.ChunkedUploadInitRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid request body",
		})
	}
	
	response, err := h.services.UploadService.InitiateChunkedUpload(c.Context(), req)
	if err != nil {
		h.logger.Error("Failed to initiate chunked upload", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.Status(201).JSON(response)
}

// GetChunkedUploadStatus returns the status of a chunked upload
func (h *Handlers) GetChunkedUploadStatus(c fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Session ID is required",
		})
	}
	
	response, err := h.services.UploadService.GetChunkedUploadStatus(c.Context(), sessionID)
	if err != nil {
		h.logger.Error("Failed to get chunked upload status", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// CompleteChunkedUpload finalizes a chunked upload
func (h *Handlers) CompleteChunkedUpload(c fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Session ID is required",
		})
	}
	
	req := models.ChunkedUploadCompleteRequest{
		SessionID: sessionID,
	}
	
	response, err := h.services.UploadService.CompleteChunkedUpload(c.Context(), req)
	if err != nil {
		h.logger.Error("Failed to complete chunked upload", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// AbortChunkedUpload cancels a chunked upload
func (h *Handlers) AbortChunkedUpload(c fiber.Ctx) error {
	sessionID := c.Params("sessionId")
	if sessionID == "" {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Session ID is required",
		})
	}
	
	if err := h.services.UploadService.AbortChunkedUpload(c.Context(), sessionID); err != nil {
		h.logger.Error("Failed to abort chunked upload", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.SendStatus(204)
}

// UploadChunk handles individual chunk uploads
func (h *Handlers) UploadChunk(c fiber.Ctx) error {
	// This would handle individual chunk uploads for chunked upload sessions
	// Implementation depends on the specific chunked upload protocol
	return c.Status(501).JSON(models.ErrorResponse{
		Error: "Chunk upload not implemented yet",
	})
}

// GetFile retrieves a file by ID
func (h *Handlers) GetFile(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	userID := h.getUserID(c)
	if userID == "" {
		return c.Status(401).JSON(models.ErrorResponse{
			Error: "User ID required",
		})
	}
	
	response, err := h.services.FileService.GetFile(c.Context(), uint(id), userID)
	if err != nil {
		h.logger.Error("Failed to get file", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// UpdateFile updates file metadata
func (h *Handlers) UpdateFile(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	userID := h.getUserID(c)
	if userID == "" {
		return c.Status(401).JSON(models.ErrorResponse{
			Error: "User ID required",
		})
	}
	
	var updates map[string]interface{}
	if err := c.Bind().JSON(&updates); err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid request body",
		})
	}
	
	response, err := h.services.FileService.UpdateFile(c.Context(), uint(id), userID, updates)
	if err != nil {
		h.logger.Error("Failed to update file", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// DeleteFile deletes a file
func (h *Handlers) DeleteFile(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	userID := h.getUserID(c)
	if userID == "" {
		return c.Status(401).JSON(models.ErrorResponse{
			Error: "User ID required",
		})
	}
	
	if err := h.services.FileService.DeleteFile(c.Context(), uint(id), userID); err != nil {
		h.logger.Error("Failed to delete file", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.SendStatus(204)
}

// ListFiles lists files with filtering and pagination
func (h *Handlers) ListFiles(c fiber.Ctx) error {
	req := models.ListFilesRequest{
		TenantID:  c.Query("tenant_id"),
		UserID:    c.Query("user_id"),
		MimeType:  c.Query("mime_type"),
		Status:    c.Query("status"),
		Page:      1,
		PageSize:  20,
		SortBy:    c.Query("sort_by", "created_at"),
		SortOrder: c.Query("sort_order", "desc"),
	}
	
	if page := c.QueryInt("page", 1); page > 0 {
		req.Page = page
	}
	if pageSize := c.QueryInt("page_size", 20); pageSize > 0 && pageSize <= 100 {
		req.PageSize = pageSize
	}
	
	response, err := h.services.FileService.ListFiles(c.Context(), req)
	if err != nil {
		h.logger.Error("Failed to list files", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// DownloadFile generates a download URL or streams file
func (h *Handlers) DownloadFile(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	userID := h.getUserID(c)
	if userID == "" {
		return c.Status(401).JSON(models.ErrorResponse{
			Error: "User ID required",
		})
	}
	
	// Check if client wants a download URL or direct stream
	if c.Query("url") == "true" {
		expiry := 15 * time.Minute
		if exp := c.Query("expiry"); exp != "" {
			if d, err := time.ParseDuration(exp); err == nil {
				expiry = d
			}
		}
		
		response, err := h.services.DownloadService.GetDownloadURL(c.Context(), uint(id), userID, expiry)
		if err != nil {
			h.logger.Error("Failed to get download URL", "error", err)
			return c.Status(500).JSON(models.ErrorResponse{
				Error: err.Error(),
			})
		}
		
		return c.JSON(response)
	}
	
	// Stream file directly
	reader, file, err := h.services.DownloadService.StreamFile(c.Context(), uint(id), userID)
	if err != nil {
		h.logger.Error("Failed to stream file", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	defer reader.Close()
	
	// Set appropriate headers
	c.Set("Content-Type", file.MimeType)
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", file.Filename))
	c.Set("Content-Length", fmt.Sprintf("%d", file.Size))
	
	return c.SendStream(reader)
}

// GetThumbnail returns a thumbnail for an image file
func (h *Handlers) GetThumbnail(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	userID := h.getUserID(c)
	if userID == "" {
		return c.Status(401).JSON(models.ErrorResponse{
			Error: "User ID required",
		})
	}
	
	reader, err := h.services.DownloadService.GetThumbnail(c.Context(), uint(id), userID)
	if err != nil {
		h.logger.Error("Failed to get thumbnail", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	defer reader.Close()
	
	c.Set("Content-Type", "image/jpeg")
	return c.SendStream(reader)
}

// ProcessFile creates a processing job for a file
func (h *Handlers) ProcessFile(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	var req models.ProcessFileRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid request body",
		})
	}
	
	response, err := h.services.ProcessingService.ProcessFile(c.Context(), uint(id), req)
	if err != nil {
		h.logger.Error("Failed to process file", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.Status(201).JSON(response)
}

// GetFileProcessingJobs returns processing jobs for a file
func (h *Handlers) GetFileProcessingJobs(c fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid file ID",
		})
	}
	
	response, err := h.services.ProcessingService.GetFileProcessingJobs(c.Context(), uint(id))
	if err != nil {
		h.logger.Error("Failed to get processing jobs", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// GetFileStats returns file statistics for a tenant
func (h *Handlers) GetFileStats(c fiber.Ctx) error {
	tenantID := c.Params("tenantId")
	if tenantID == "" {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Tenant ID is required",
		})
	}
	
	response, err := h.services.FileService.GetFileStats(c.Context(), tenantID)
	if err != nil {
		h.logger.Error("Failed to get file stats", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// GetTenantQuota returns quota information for a tenant
func (h *Handlers) GetTenantQuota(c fiber.Ctx) error {
	tenantID := c.Params("tenantId")
	if tenantID == "" {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Tenant ID is required",
		})
	}
	
	response, err := h.services.QuotaService.GetTenantQuota(c.Context(), tenantID)
	if err != nil {
		h.logger.Error("Failed to get tenant quota", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// SetTenantQuota sets quota limits for a tenant
func (h *Handlers) SetTenantQuota(c fiber.Ctx) error {
	tenantID := c.Params("tenantId")
	if tenantID == "" {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Tenant ID is required",
		})
	}
	
	var req struct {
		StorageLimit   int64 `json:"storage_limit"`
		FileCountLimit int   `json:"file_count_limit"`
	}
	
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(400).JSON(models.ErrorResponse{
			Error: "Invalid request body",
		})
	}
	
	if err := h.services.QuotaService.SetTenantQuota(c.Context(), tenantID, req.StorageLimit, req.FileCountLimit); err != nil {
		h.logger.Error("Failed to set tenant quota", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.SendStatus(204)
}

// GetQuotaExceeded returns tenants that have exceeded quotas
func (h *Handlers) GetQuotaExceeded(c fiber.Ctx) error {
	response, err := h.services.QuotaService.GetQuotaExceededTenants(c.Context())
	if err != nil {
		h.logger.Error("Failed to get quota exceeded tenants", "error", err)
		return c.Status(500).JSON(models.ErrorResponse{
			Error: err.Error(),
		})
	}
	
	return c.JSON(response)
}

// Helper methods

func (h *Handlers) getUserID(c fiber.Ctx) string {
	// In production, this would extract user ID from JWT token or session
	// For now, check from header or query parameter
	if userID := c.Get("X-User-ID"); userID != "" {
		return userID
	}
	if userID := c.Query("user_id"); userID != "" {
		return userID
	}
	if userID := c.Locals("userID"); userID != nil {
		if uid, ok := userID.(string); ok {
			return uid
		}
	}
	return ""
}