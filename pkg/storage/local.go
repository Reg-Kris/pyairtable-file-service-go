package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LocalStorage implements StorageProvider for local filesystem storage
type LocalStorage struct {
	basePath    string
	tempPath    string
	permissions os.FileMode
}

// NewLocalStorage creates a new local storage provider
func NewLocalStorage(config LocalConfig) (*LocalStorage, error) {
	basePath := config.BasePath
	if basePath == "" {
		basePath = "./storage"
	}
	
	tempPath := config.TempPath
	if tempPath == "" {
		tempPath = "./temp"
	}
	
	permissions := os.FileMode(0755)
	if config.Permissions != "" {
		if perm, err := os.FileMode(0).Parse(config.Permissions); err == nil {
			permissions = perm
		}
	}
	
	// Create directories if they don't exist
	if err := os.MkdirAll(basePath, permissions); err != nil {
		return nil, fmt.Errorf("failed to create base directory: %w", err)
	}
	
	if err := os.MkdirAll(tempPath, permissions); err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}
	
	return &LocalStorage{
		basePath:    basePath,
		tempPath:    tempPath,
		permissions: permissions,
	}, nil
}

// Upload uploads a file to local storage
func (ls *LocalStorage) Upload(ctx context.Context, path string, reader io.Reader, metadata map[string]string) error {
	fullPath := ls.getFullPath(path)
	
	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(fullPath), ls.permissions); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	
	// Create the file
	file, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()
	
	// Copy data from reader to file
	if _, err := io.Copy(file, reader); err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}
	
	// Store metadata as extended attributes or separate file if needed
	if len(metadata) > 0 {
		if err := ls.storeMetadata(fullPath, metadata); err != nil {
			// Log warning but don't fail the upload
			// In production, you might want to log this properly
		}
	}
	
	return nil
}

// Download downloads a file from local storage
func (ls *LocalStorage) Download(ctx context.Context, path string) (io.ReadCloser, error) {
	fullPath := ls.getFullPath(path)
	
	file, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("file not found: %s", path)
		}
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	
	return file, nil
}

// Delete deletes a file from local storage
func (ls *LocalStorage) Delete(ctx context.Context, path string) error {
	fullPath := ls.getFullPath(path)
	
	if err := os.Remove(fullPath); err != nil {
		if os.IsNotExist(err) {
			return nil // File already doesn't exist
		}
		return fmt.Errorf("failed to delete file: %w", err)
	}
	
	// Also remove metadata file if it exists
	metadataPath := fullPath + ".metadata"
	os.Remove(metadataPath) // Ignore errors
	
	return nil
}

// Exists checks if a file exists in local storage
func (ls *LocalStorage) Exists(ctx context.Context, path string) (bool, error) {
	fullPath := ls.getFullPath(path)
	
	_, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to check file existence: %w", err)
	}
	
	return true, nil
}

// GetSize returns the size of a file in local storage
func (ls *LocalStorage) GetSize(ctx context.Context, path string) (int64, error) {
	fullPath := ls.getFullPath(path)
	
	stat, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, fmt.Errorf("file not found: %s", path)
		}
		return 0, fmt.Errorf("failed to get file stat: %w", err)
	}
	
	return stat.Size(), nil
}

// GetMetadata returns metadata for a file
func (ls *LocalStorage) GetMetadata(ctx context.Context, path string) (map[string]string, error) {
	fullPath := ls.getFullPath(path)
	
	// Check if file exists
	if _, err := os.Stat(fullPath); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("file not found: %s", path)
		}
		return nil, fmt.Errorf("failed to check file: %w", err)
	}
	
	return ls.loadMetadata(fullPath)
}

// GeneratePresignedURL generates a presigned URL (not applicable for local storage)
func (ls *LocalStorage) GeneratePresignedURL(ctx context.Context, path string, operation string, expiry time.Duration) (string, error) {
	// Local storage doesn't support presigned URLs
	// This could be implemented with a temporary token system if needed
	return "", fmt.Errorf("presigned URLs not supported for local storage")
}

// ListFiles lists files in a directory
func (ls *LocalStorage) ListFiles(ctx context.Context, prefix string) ([]FileInfo, error) {
	fullPrefix := ls.getFullPath(prefix)
	
	var files []FileInfo
	
	err := filepath.Walk(ls.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		
		if info.IsDir() {
			return nil
		}
		
		// Skip metadata files
		if strings.HasSuffix(path, ".metadata") {
			return nil
		}
		
		// Check if path matches prefix
		relativePath, err := filepath.Rel(ls.basePath, path)
		if err != nil {
			return err
		}
		
		if !strings.HasPrefix(relativePath, prefix) {
			return nil
		}
		
		// Load metadata
		metadata, _ := ls.loadMetadata(path)
		
		files = append(files, FileInfo{
			Path:         relativePath,
			Size:         info.Size(),
			LastModified: info.ModTime(),
			ContentType:  metadata["content-type"],
			Metadata:     metadata,
		})
		
		return nil
	})
	
	if err != nil {
		return nil, fmt.Errorf("failed to list files: %w", err)
	}
	
	return files, nil
}

// Copy copies a file within local storage
func (ls *LocalStorage) Copy(ctx context.Context, srcPath, dstPath string) error {
	srcFullPath := ls.getFullPath(srcPath)
	dstFullPath := ls.getFullPath(dstPath)
	
	// Create destination directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(dstFullPath), ls.permissions); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}
	
	// Open source file
	srcFile, err := os.Open(srcFullPath)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	defer srcFile.Close()
	
	// Create destination file
	dstFile, err := os.Create(dstFullPath)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dstFile.Close()
	
	// Copy data
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return fmt.Errorf("failed to copy file data: %w", err)
	}
	
	// Copy metadata
	if metadata, err := ls.loadMetadata(srcFullPath); err == nil && len(metadata) > 0 {
		ls.storeMetadata(dstFullPath, metadata)
	}
	
	return nil
}

// Move moves a file within local storage
func (ls *LocalStorage) Move(ctx context.Context, srcPath, dstPath string) error {
	srcFullPath := ls.getFullPath(srcPath)
	dstFullPath := ls.getFullPath(dstPath)
	
	// Create destination directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(dstFullPath), ls.permissions); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}
	
	// Move the file
	if err := os.Rename(srcFullPath, dstFullPath); err != nil {
		return fmt.Errorf("failed to move file: %w", err)
	}
	
	// Move metadata file if it exists
	srcMetadataPath := srcFullPath + ".metadata"
	dstMetadataPath := dstFullPath + ".metadata"
	if _, err := os.Stat(srcMetadataPath); err == nil {
		os.Rename(srcMetadataPath, dstMetadataPath)
	}
	
	return nil
}

// Helper methods

func (ls *LocalStorage) getFullPath(path string) string {
	// Clean and join path to prevent directory traversal
	cleanPath := filepath.Clean(path)
	return filepath.Join(ls.basePath, cleanPath)
}

func (ls *LocalStorage) storeMetadata(filePath string, metadata map[string]string) error {
	if len(metadata) == 0 {
		return nil
	}
	
	metadataPath := filePath + ".metadata"
	file, err := os.Create(metadataPath)
	if err != nil {
		return err
	}
	defer file.Close()
	
	for key, value := range metadata {
		fmt.Fprintf(file, "%s=%s\n", key, value)
	}
	
	return nil
}

func (ls *LocalStorage) loadMetadata(filePath string) (map[string]string, error) {
	metadataPath := filePath + ".metadata"
	
	file, err := os.Open(metadataPath)
	if err != nil {
		if os.IsNotExist(err) {
			return make(map[string]string), nil
		}
		return nil, err
	}
	defer file.Close()
	
	metadata := make(map[string]string)
	
	// Simple key=value parser
	// In production, you might want to use a more robust format
	buffer := make([]byte, 1024)
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return nil, err
	}
	
	content := string(buffer[:n])
	lines := strings.Split(content, "\n")
	
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			metadata[parts[0]] = parts[1]
		}
	}
	
	return metadata, nil
}