package services

import (
	"bytes"
	"testing"
)

func BenchmarkFileService_CalculateFileHash(b *testing.B) {
	fs := &FileService{}
	content := make([]byte, 1024*1024) // 1MB of data
	
	// Fill with some data
	for i := range content {
		content[i] = byte(i % 256)
	}
	
	b.ResetTimer()
	b.ReportAllocs()
	
	for i := 0; i < b.N; i++ {
		reader := bytes.NewReader(content)
		_, err := fs.CalculateFileHash(reader)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFileService_GenerateFilePath(b *testing.B) {
	fs := &FileService{}
	
	b.ResetTimer()
	b.ReportAllocs()
	
	for i := 0; i < b.N; i++ {
		_ = fs.GenerateFilePath("tenant-123", "user-456", "test.jpg")
	}
}