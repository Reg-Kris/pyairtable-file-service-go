package services

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/textproto"
	"testing"

	"github.com/pyairtable/file-service/internal/config"
	"github.com/pyairtable/file-service/internal/models"
)

func TestFileService_CalculateFileHash(t *testing.T) {
	fs := &FileService{}
	
	testCases := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "simple content",
			content:  "hello world",
			expected: "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9",
		},
		{
			name:     "empty content",
			content:  "",
			expected: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			reader := bytes.NewReader([]byte(tc.content))
			hash, err := fs.CalculateFileHash(reader)
			
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			
			if hash != tc.expected {
				t.Errorf("Expected hash %s, got %s", tc.expected, hash)
			}
		})
	}
}

func TestFileService_GenerateFilePath(t *testing.T) {
	fs := &FileService{}
	
	tenantID := "tenant-123"
	userID := "user-456"
	filename := "test.jpg"
	
	path := fs.GenerateFilePath(tenantID, userID, filename)
	
	if path == "" {
		t.Error("Generated path should not be empty")
	}
	
	// Should contain tenant and user ID
	if !bytes.Contains([]byte(path), []byte(tenantID)) {
		t.Error("Path should contain tenant ID")
	}
	
	if !bytes.Contains([]byte(path), []byte(userID)) {
		t.Error("Path should contain user ID")
	}
}

func TestFileService_ValidateFile(t *testing.T) {
	config := &config.Config{
		Security: config.SecurityConfig{
			MaxUploadSize:     1024 * 1024, // 1MB
			BlockedExtensions: []string{".exe", ".bat"},
		},
	}
	
	fs := &FileService{config: config}
	
	testCases := []struct {
		name        string
		filename    string
		size        int64
		shouldError bool
	}{
		{
			name:        "valid file",
			filename:    "test.jpg",
			size:        1024,
			shouldError: false,
		},
		{
			name:        "file too large",
			filename:    "large.jpg",
			size:        2 * 1024 * 1024, // 2MB
			shouldError: true,
		},
		{
			name:        "blocked extension",
			filename:    "malware.exe",
			size:        1024,
			shouldError: true,
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Create a mock multipart file header
			header := &multipart.FileHeader{
				Filename: tc.filename,
				Size:     tc.size,
				Header:   make(textproto.MIMEHeader),
			}
			
			// Create a dummy file reader
			reader := bytes.NewReader([]byte("dummy content"))
			
			err := fs.ValidateFile(context.Background(), reader, header)
			
			if tc.shouldError && err == nil {
				t.Error("Expected error but got none")
			}
			
			if !tc.shouldError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

func TestFileService_fileToResponse(t *testing.T) {
	fs := &FileService{}
	
	file := &models.File{
		BaseModel: models.BaseModel{ID: 1},
		TenantID:  "tenant-123",
		UserID:    "user-456",
		Filename:  "test.jpg",
		Size:      1024,
		MimeType:  "image/jpeg",
		Tags: []models.FileTag{
			{Tag: "tag1"},
			{Tag: "tag2"},
		},
	}
	
	response := fs.fileToResponse(file)
	
	if response.ID != file.ID {
		t.Errorf("Expected ID %d, got %d", file.ID, response.ID)
	}
	
	if response.TenantID != file.TenantID {
		t.Errorf("Expected TenantID %s, got %s", file.TenantID, response.TenantID)
	}
	
	if len(response.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(response.Tags))
	}
}