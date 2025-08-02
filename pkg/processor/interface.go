package processor

import (
	"context"
	"io"
)

// FileProcessor defines the interface for file processing operations
type FileProcessor interface {
	// ProcessImage processes images (resize, crop, convert)
	ProcessImage(ctx context.Context, input io.Reader, options ImageProcessingOptions) (io.Reader, error)
	
	// GenerateThumbnail generates a thumbnail for an image
	GenerateThumbnail(ctx context.Context, input io.Reader, options ThumbnailOptions) (io.Reader, error)
	
	// ExtractMetadata extracts metadata from files
	ExtractMetadata(ctx context.Context, input io.Reader, mimeType string) (map[string]interface{}, error)
	
	// ScanForVirus scans file for viruses (placeholder for integration with antivirus)
	ScanForVirus(ctx context.Context, input io.Reader) (VirusScanResult, error)
	
	// ProcessPDF processes PDF files (generate previews, extract text)
	ProcessPDF(ctx context.Context, input io.Reader, options PDFProcessingOptions) (io.Reader, error)
	
	// ProcessVideo processes video files (transcode, generate thumbnails)
	ProcessVideo(ctx context.Context, input io.Reader, options VideoProcessingOptions) (io.Reader, error)
}

// ImageProcessingOptions defines options for image processing
type ImageProcessingOptions struct {
	Operation string            // resize, crop, convert
	Width     int               // target width
	Height    int               // target height
	Quality   int               // compression quality (1-100)
	Format    string            // target format (jpeg, png, webp)
	CropMode  string            // crop mode (center, top, bottom, left, right)
	Metadata  map[string]string // additional metadata
}

// ThumbnailOptions defines options for thumbnail generation
type ThumbnailOptions struct {
	Width   int    // thumbnail width
	Height  int    // thumbnail height
	Quality int    // compression quality
	Format  string // output format
	Crop    bool   // whether to crop or maintain aspect ratio
}

// PDFProcessingOptions defines options for PDF processing
type PDFProcessingOptions struct {
	Operation string // preview, extract_text, split
	PageRange string // page range for operations (e.g., "1-5", "all")
	DPI       int    // DPI for preview generation
	Format    string // output format for previews (png, jpeg)
}

// VideoProcessingOptions defines options for video processing
type VideoProcessingOptions struct {
	Operation   string // transcode, thumbnail, extract_audio
	Codec       string // video codec (h264, h265, vp9)
	Resolution  string // target resolution (720p, 1080p, 4k)
	Bitrate     int    // target bitrate
	FrameRate   int    // target frame rate
	ThumbnailAt int    // timestamp for thumbnail (seconds)
}

// VirusScanResult represents the result of a virus scan
type VirusScanResult struct {
	Clean      bool              `json:"clean"`
	Threats    []string          `json:"threats,omitempty"`
	ScanEngine string            `json:"scan_engine"`
	ScanTime   int64             `json:"scan_time"`
	Details    map[string]string `json:"details,omitempty"`
}

// ProcessingResult represents the result of any processing operation
type ProcessingResult struct {
	Success    bool              `json:"success"`
	OutputPath string            `json:"output_path,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	Error      string            `json:"error,omitempty"`
	Duration   int64             `json:"duration"` // processing time in milliseconds
}

// Common metadata fields that can be extracted
type FileMetadata struct {
	// Common fields
	Size        int64             `json:"size"`
	MimeType    string            `json:"mime_type"`
	Checksum    string            `json:"checksum"`
	CreatedAt   string            `json:"created_at,omitempty"`
	ModifiedAt  string            `json:"modified_at,omitempty"`
	
	// Image specific
	Width       int               `json:"width,omitempty"`
	Height      int               `json:"height,omitempty"`
	ColorSpace  string            `json:"color_space,omitempty"`
	BitDepth    int               `json:"bit_depth,omitempty"`
	Compression string            `json:"compression,omitempty"`
	
	// Video specific
	Duration    float64           `json:"duration,omitempty"`
	FrameRate   float64           `json:"frame_rate,omitempty"`
	Bitrate     int               `json:"bitrate,omitempty"`
	VideoCodec  string            `json:"video_codec,omitempty"`
	AudioCodec  string            `json:"audio_codec,omitempty"`
	
	// Document specific
	PageCount   int               `json:"page_count,omitempty"`
	Author      string            `json:"author,omitempty"`
	Title       string            `json:"title,omitempty"`
	Subject     string            `json:"subject,omitempty"`
	Keywords    string            `json:"keywords,omitempty"`
	
	// EXIF data for images
	ExifData    map[string]interface{} `json:"exif_data,omitempty"`
	
	// Custom metadata
	Custom      map[string]interface{} `json:"custom,omitempty"`
}