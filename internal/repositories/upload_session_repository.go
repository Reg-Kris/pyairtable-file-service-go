package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/pyairtable/file-service/internal/models"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// UploadSessionRepositoryInterface defines the interface for upload session repository operations
type UploadSessionRepositoryInterface interface {
	Create(ctx context.Context, session *models.UploadSession) error
	GetByID(ctx context.Context, sessionID string) (*models.UploadSession, error)
	Update(ctx context.Context, session *models.UploadSession) error
	Delete(ctx context.Context, sessionID string) error
	MarkChunkUploaded(ctx context.Context, sessionID string, chunkNumber int) error
	GetChunkStatus(ctx context.Context, sessionID string) (map[string]bool, error)
	IsSessionComplete(ctx context.Context, sessionID string) (bool, error)
	CleanupExpiredSessions(ctx context.Context) error
	GetActiveSessions(ctx context.Context, tenantID, userID string) ([]models.UploadSession, error)
}

// UploadSessionRepository implements UploadSessionRepositoryInterface
type UploadSessionRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

// NewUploadSessionRepository creates a new upload session repository
func NewUploadSessionRepository(db *gorm.DB, redisClient *redis.Client) UploadSessionRepositoryInterface {
	return &UploadSessionRepository{
		db:    db,
		redis: redisClient,
	}
}

// Create creates a new upload session
func (usr *UploadSessionRepository) Create(ctx context.Context, session *models.UploadSession) error {
	// Store in database
	if err := usr.db.WithContext(ctx).Create(session).Error; err != nil {
		return fmt.Errorf("failed to create upload session: %w", err)
	}
	
	// Store in Redis for fast access
	if usr.redis != nil {
		sessionData, err := json.Marshal(session)
		if err != nil {
			return fmt.Errorf("failed to marshal session data: %w", err)
		}
		
		key := fmt.Sprintf("upload_session:%s", session.SessionID)
		ttl := time.Until(session.ExpiresAt)
		
		if err := usr.redis.Set(ctx, key, sessionData, ttl).Err(); err != nil {
			// Log error but don't fail the operation
			// The session is still stored in the database
			fmt.Printf("Warning: failed to store session in Redis: %v\n", err)
		}
	}
	
	return nil
}

// GetByID retrieves an upload session by ID
func (usr *UploadSessionRepository) GetByID(ctx context.Context, sessionID string) (*models.UploadSession, error) {
	// Try Redis first for better performance
	if usr.redis != nil {
		key := fmt.Sprintf("upload_session:%s", sessionID)
		data, err := usr.redis.Get(ctx, key).Result()
		if err == nil {
			var session models.UploadSession
			if err := json.Unmarshal([]byte(data), &session); err == nil {
				return &session, nil
			}
		}
	}
	
	// Fallback to database
	var session models.UploadSession
	err := usr.db.WithContext(ctx).
		Where("session_id = ?", sessionID).
		First(&session).Error
	
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("upload session not found: %s", sessionID)
		}
		return nil, fmt.Errorf("failed to get upload session: %w", err)
	}
	
	// Update Redis cache if available
	if usr.redis != nil {
		sessionData, _ := json.Marshal(&session)
		key := fmt.Sprintf("upload_session:%s", sessionID)
		ttl := time.Until(session.ExpiresAt)
		if ttl > 0 {
			usr.redis.Set(ctx, key, sessionData, ttl)
		}
	}
	
	return &session, nil
}

// Update updates an upload session
func (usr *UploadSessionRepository) Update(ctx context.Context, session *models.UploadSession) error {
	// Update database
	if err := usr.db.WithContext(ctx).Save(session).Error; err != nil {
		return fmt.Errorf("failed to update upload session: %w", err)
	}
	
	// Update Redis cache
	if usr.redis != nil {
		sessionData, err := json.Marshal(session)
		if err == nil {
			key := fmt.Sprintf("upload_session:%s", session.SessionID)
			ttl := time.Until(session.ExpiresAt)
			if ttl > 0 {
				usr.redis.Set(ctx, key, sessionData, ttl)
			}
		}
	}
	
	return nil
}

// Delete deletes an upload session
func (usr *UploadSessionRepository) Delete(ctx context.Context, sessionID string) error {
	// Delete from database
	if err := usr.db.WithContext(ctx).
		Where("session_id = ?", sessionID).
		Delete(&models.UploadSession{}).Error; err != nil {
		return fmt.Errorf("failed to delete upload session: %w", err)
	}
	
	// Delete from Redis
	if usr.redis != nil {
		key := fmt.Sprintf("upload_session:%s", sessionID)
		usr.redis.Del(ctx, key)
		
		// Also delete chunk status
		chunkKey := fmt.Sprintf("upload_chunks:%s", sessionID)
		usr.redis.Del(ctx, chunkKey)
	}
	
	return nil
}

// MarkChunkUploaded marks a chunk as uploaded
func (usr *UploadSessionRepository) MarkChunkUploaded(ctx context.Context, sessionID string, chunkNumber int) error {
	// Update in Redis for fast access
	if usr.redis != nil {
		chunkKey := fmt.Sprintf("upload_chunks:%s", sessionID)
		field := fmt.Sprintf("chunk_%d", chunkNumber)
		
		if err := usr.redis.HSet(ctx, chunkKey, field, "true").Err(); err != nil {
			return fmt.Errorf("failed to mark chunk as uploaded in Redis: %w", err)
		}
		
		// Set expiration on the chunk status hash
		usr.redis.Expire(ctx, chunkKey, 24*time.Hour)
	}
	
	// Also update the session in the database
	session, err := usr.GetByID(ctx, sessionID)
	if err != nil {
		return err
	}
	
	if session.UploadedChunks == nil {
		session.UploadedChunks = make(map[string]bool)
	}
	
	session.UploadedChunks[fmt.Sprintf("chunk_%d", chunkNumber)] = true
	
	return usr.Update(ctx, session)
}

// GetChunkStatus returns the upload status of all chunks
func (usr *UploadSessionRepository) GetChunkStatus(ctx context.Context, sessionID string) (map[string]bool, error) {
	// Try Redis first
	if usr.redis != nil {
		chunkKey := fmt.Sprintf("upload_chunks:%s", sessionID)
		chunks, err := usr.redis.HGetAll(ctx, chunkKey).Result()
		if err == nil && len(chunks) > 0 {
			chunkStatus := make(map[string]bool)
			for field, value := range chunks {
				chunkStatus[field] = value == "true"
			}
			return chunkStatus, nil
		}
	}
	
	// Fallback to database
	session, err := usr.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	
	if session.UploadedChunks == nil {
		return make(map[string]bool), nil
	}
	
	return session.UploadedChunks, nil
}

// IsSessionComplete checks if all chunks have been uploaded
func (usr *UploadSessionRepository) IsSessionComplete(ctx context.Context, sessionID string) (bool, error) {
	session, err := usr.GetByID(ctx, sessionID)
	if err != nil {
		return false, err
	}
	
	chunkStatus, err := usr.GetChunkStatus(ctx, sessionID)
	if err != nil {
		return false, err
	}
	
	uploadedCount := 0
	for _, uploaded := range chunkStatus {
		if uploaded {
			uploadedCount++
		}
	}
	
	return uploadedCount >= session.TotalChunks, nil
}

// CleanupExpiredSessions removes expired upload sessions
func (usr *UploadSessionRepository) CleanupExpiredSessions(ctx context.Context) error {
	// Delete expired sessions from database
	err := usr.db.WithContext(ctx).
		Where("expires_at < ?", time.Now()).
		Delete(&models.UploadSession{}).Error
	
	if err != nil {
		return fmt.Errorf("failed to cleanup expired sessions: %w", err)
	}
	
	// Note: Redis entries will expire automatically due to TTL
	
	return nil
}

// GetActiveSessions retrieves active upload sessions for a user
func (usr *UploadSessionRepository) GetActiveSessions(ctx context.Context, tenantID, userID string) ([]models.UploadSession, error) {
	var sessions []models.UploadSession
	
	query := usr.db.WithContext(ctx).
		Where("status = ? AND expires_at > ?", models.SessionStatusActive, time.Now())
	
	if tenantID != "" {
		query = query.Where("tenant_id = ?", tenantID)
	}
	
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	
	err := query.
		Order("created_at DESC").
		Find(&sessions).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get active sessions: %w", err)
	}
	
	return sessions, nil
}