package processor

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
)

// ImageProcessor handles image processing operations
type ImageProcessor struct {
	maxWidth  int
	maxHeight int
	quality   int
}

// NewImageProcessor creates a new image processor
func NewImageProcessor(maxWidth, maxHeight, quality int) *ImageProcessor {
	if maxWidth <= 0 {
		maxWidth = 4096
	}
	if maxHeight <= 0 {
		maxHeight = 4096
	}
	if quality <= 0 || quality > 100 {
		quality = 85
	}
	
	return &ImageProcessor{
		maxWidth:  maxWidth,
		maxHeight: maxHeight,
		quality:   quality,
	}
}

// ProcessImage processes images according to the given options
func (ip *ImageProcessor) ProcessImage(ctx context.Context, input io.Reader, options ImageProcessingOptions) (io.Reader, error) {
	// Read image data
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("failed to read image data: %w", err)
	}
	
	// Decode image
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}
	
	// Apply processing based on operation
	var processedImg image.Image
	
	switch options.Operation {
	case "resize":
		processedImg = ip.resizeImage(img, options)
	case "crop":
		processedImg = ip.cropImage(img, options)
	case "convert":
		processedImg = img // No transformation needed for conversion
	default:
		return nil, fmt.Errorf("unsupported image operation: %s", options.Operation)
	}
	
	// Validate dimensions
	bounds := processedImg.Bounds()
	if bounds.Dx() > ip.maxWidth || bounds.Dy() > ip.maxHeight {
		return nil, fmt.Errorf("processed image exceeds maximum dimensions (%dx%d)", ip.maxWidth, ip.maxHeight)
	}
	
	// Encode image to output format
	outputFormat := options.Format
	if outputFormat == "" {
		outputFormat = format
	}
	
	quality := options.Quality
	if quality <= 0 {
		quality = ip.quality
	}
	
	return ip.encodeImage(processedImg, outputFormat, quality)
}

// GenerateThumbnail generates a thumbnail for an image
func (ip *ImageProcessor) GenerateThumbnail(ctx context.Context, input io.Reader, options ThumbnailOptions) (io.Reader, error) {
	// Read image data
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("failed to read image data: %w", err)
	}
	
	// Decode image
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}
	
	// Generate thumbnail
	var thumbnail image.Image
	
	if options.Crop {
		// Crop to exact dimensions
		thumbnail = imaging.Fill(img, options.Width, options.Height, imaging.Center, imaging.Lanczos)
	} else {
		// Maintain aspect ratio
		thumbnail = imaging.Fit(img, options.Width, options.Height, imaging.Lanczos)
	}
	
	// Set output format
	format := options.Format
	if format == "" {
		format = "jpeg"
	}
	
	quality := options.Quality
	if quality <= 0 {
		quality = 85
	}
	
	return ip.encodeImage(thumbnail, format, quality)
}

// ExtractImageMetadata extracts metadata from image files
func (ip *ImageProcessor) ExtractImageMetadata(ctx context.Context, input io.Reader) (map[string]interface{}, error) {
	// Read image data
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("failed to read image data: %w", err)
	}
	
	// Detect MIME type
	mtype := mimetype.Detect(data)
	
	// Decode image to get dimensions
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}
	
	bounds := img.Bounds()
	
	metadata := map[string]interface{}{
		"mime_type":   mtype.String(),
		"format":      format,
		"width":       bounds.Dx(),
		"height":      bounds.Dy(),
		"size":        len(data),
		"aspect_ratio": float64(bounds.Dx()) / float64(bounds.Dy()),
	}
	
	// Extract color model information
	switch img.ColorModel() {
	case image.GrayModel:
		metadata["color_space"] = "grayscale"
	case image.RGBAModel:
		metadata["color_space"] = "rgba"
	case image.NRGBAModel:
		metadata["color_space"] = "nrgba"
	case image.YCbCrModel:
		metadata["color_space"] = "ycbcr"
	default:
		metadata["color_space"] = "unknown"
	}
	
	// TODO: Extract EXIF data if needed
	// This would require additional libraries like github.com/rwcarlsen/goexif/exif
	
	return metadata, nil
}

// Helper methods

func (ip *ImageProcessor) resizeImage(img image.Image, options ImageProcessingOptions) image.Image {
	if options.Width <= 0 && options.Height <= 0 {
		return img
	}
	
	// If only width or height is specified, maintain aspect ratio
	if options.Width > 0 && options.Height <= 0 {
		return imaging.Resize(img, options.Width, 0, imaging.Lanczos)
	}
	if options.Height > 0 && options.Width <= 0 {
		return imaging.Resize(img, 0, options.Height, imaging.Lanczos)
	}
	
	// Both dimensions specified
	return imaging.Resize(img, options.Width, options.Height, imaging.Lanczos)
}

func (ip *ImageProcessor) cropImage(img image.Image, options ImageProcessingOptions) image.Image {
	if options.Width <= 0 || options.Height <= 0 {
		return img
	}
	
	var anchor imaging.Anchor
	
	switch options.CropMode {
	case "top":
		anchor = imaging.Top
	case "bottom":
		anchor = imaging.Bottom
	case "left":
		anchor = imaging.Left
	case "right":
		anchor = imaging.Right
	default:
		anchor = imaging.Center
	}
	
	return imaging.Fill(img, options.Width, options.Height, anchor, imaging.Lanczos)
}

func (ip *ImageProcessor) encodeImage(img image.Image, format string, quality int) (io.Reader, error) {
	var buf bytes.Buffer
	
	switch format {
	case "jpeg", "jpg":
		err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality})
		if err != nil {
			return nil, fmt.Errorf("failed to encode JPEG: %w", err)
		}
		
	case "png":
		err := png.Encode(&buf, img)
		if err != nil {
			return nil, fmt.Errorf("failed to encode PNG: %w", err)
		}
		
	default:
		return nil, fmt.Errorf("unsupported output format: %s", format)
	}
	
	return bytes.NewReader(buf.Bytes()), nil
}

// IsImageMimeType checks if a MIME type represents an image
func IsImageMimeType(mimeType string) bool {
	switch mimeType {
	case "image/jpeg", "image/jpg", "image/png", "image/gif", "image/webp", "image/tiff", "image/bmp":
		return true
	default:
		return false
	}
}

// GetImageFormat returns the image format from MIME type
func GetImageFormat(mimeType string) string {
	switch mimeType {
	case "image/jpeg", "image/jpg":
		return "jpeg"
	case "image/png":
		return "png"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	case "image/tiff":
		return "tiff"
	case "image/bmp":
		return "bmp"
	default:
		return "unknown"
	}
}