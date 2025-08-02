package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/pyairtable/file-service/pkg/storage"
)

type Config struct {
	Server     ServerConfig     `yaml:"server"`
	Database   DatabaseConfig   `yaml:"database"`
	Redis      RedisConfig      `yaml:"redis"`
	JWT        JWTConfig        `yaml:"jwt"`
	CORS       CORSConfig       `yaml:"cors"`
	Storage    storage.Config   `yaml:"storage"`
	Processing ProcessingConfig `yaml:"processing"`
	Security   SecurityConfig   `yaml:"security"`
	LogLevel   string           `yaml:"log_level"`
}

type ServerConfig struct {
	Port string `yaml:"port"`
	Host string `yaml:"host"`
}

type DatabaseConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Name     string `yaml:"name"`
	SSLMode  string `yaml:"ssl_mode"`
}

type RedisConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type JWTConfig struct {
	Secret string `yaml:"secret"`
	TTL    int    `yaml:"ttl"`
}

type CORSConfig struct {
	AllowedOrigins string `yaml:"allowed_origins"`
}

type ProcessingConfig struct {
	MaxFileSize     int64 `yaml:"max_file_size"`
	MaxImageWidth   int   `yaml:"max_image_width"`
	MaxImageHeight  int   `yaml:"max_image_height"`
	ImageQuality    int   `yaml:"image_quality"`
	WorkerCount     int   `yaml:"worker_count"`
	JobTimeout      int   `yaml:"job_timeout_seconds"`
}

type SecurityConfig struct {
	EnableVirusScan     bool     `yaml:"enable_virus_scan"`
	AllowedMimeTypes    []string `yaml:"allowed_mime_types"`
	BlockedExtensions   []string `yaml:"blocked_extensions"`
	MaxUploadSize       int64    `yaml:"max_upload_size"`
	RequireAuth         bool     `yaml:"require_auth"`
	EnableRateLimit     bool     `yaml:"enable_rate_limit"`
	RateLimitRequests   int      `yaml:"rate_limit_requests"`
	RateLimitWindow     int      `yaml:"rate_limit_window_seconds"`
}

func Load() (*Config, error) {
	config := &Config{
		Server: ServerConfig{
			Port: getEnv("PORT", "8080"),
			Host: getEnv("HOST", "0.0.0.0"),
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnvAsInt("DB_PORT", 5432),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			Name:     getEnv("DB_NAME", "file_service_db"),
			SSLMode:  getEnv("DB_SSL_MODE", "disable"),
		},
		Redis: RedisConfig{
			Host:     getEnv("REDIS_HOST", "localhost"),
			Port:     getEnvAsInt("REDIS_PORT", 6379),
			Password: getEnv("REDIS_PASSWORD", ""),
			DB:       getEnvAsInt("REDIS_DB", 0),
		},
		JWT: JWTConfig{
			Secret: getEnv("JWT_SECRET", "your-secret-key"),
			TTL:    getEnvAsInt("JWT_TTL", 3600),
		},
		CORS: CORSConfig{
			AllowedOrigins: getEnv("CORS_ALLOWED_ORIGINS", "*"),
		},
		Storage: storage.Config{
			Provider: getEnv("STORAGE_PROVIDER", "local"),
			Local: storage.LocalConfig{
				BasePath:    getEnv("STORAGE_LOCAL_PATH", "./storage"),
				TempPath:    getEnv("STORAGE_TEMP_PATH", "./temp"),
				Permissions: getEnv("STORAGE_PERMISSIONS", "0755"),
			},
			S3: storage.S3Config{
				Region:          getEnv("S3_REGION", "us-east-1"),
				Bucket:          getEnv("S3_BUCKET", ""),
				AccessKeyID:     getEnv("S3_ACCESS_KEY_ID", ""),
				SecretAccessKey: getEnv("S3_SECRET_ACCESS_KEY", ""),
				Endpoint:        getEnv("S3_ENDPOINT", ""),
				UseSSL:          getEnvAsBool("S3_USE_SSL", true),
				PathStyle:       getEnvAsBool("S3_PATH_STYLE", false),
			},
			GCS: storage.GCSConfig{
				ProjectID:       getEnv("GCS_PROJECT_ID", ""),
				Bucket:          getEnv("GCS_BUCKET", ""),
				CredentialsFile: getEnv("GCS_CREDENTIALS_FILE", ""),
				CredentialsJSON: getEnv("GCS_CREDENTIALS_JSON", ""),
			},
		},
		Processing: ProcessingConfig{
			MaxFileSize:    getEnvAsInt64("PROCESSING_MAX_FILE_SIZE", 100*1024*1024), // 100MB
			MaxImageWidth:  getEnvAsInt("PROCESSING_MAX_IMAGE_WIDTH", 4096),
			MaxImageHeight: getEnvAsInt("PROCESSING_MAX_IMAGE_HEIGHT", 4096),
			ImageQuality:   getEnvAsInt("PROCESSING_IMAGE_QUALITY", 85),
			WorkerCount:    getEnvAsInt("PROCESSING_WORKER_COUNT", 4),
			JobTimeout:     getEnvAsInt("PROCESSING_JOB_TIMEOUT", 300), // 5 minutes
		},
		Security: SecurityConfig{
			EnableVirusScan:   getEnvAsBool("SECURITY_ENABLE_VIRUS_SCAN", true),
			AllowedMimeTypes:  strings.Split(getEnv("SECURITY_ALLOWED_MIME_TYPES", ""), ","),
			BlockedExtensions: strings.Split(getEnv("SECURITY_BLOCKED_EXTENSIONS", ".exe,.bat,.cmd,.com,.pif,.scr"), ","),
			MaxUploadSize:     getEnvAsInt64("SECURITY_MAX_UPLOAD_SIZE", 500*1024*1024), // 500MB
			RequireAuth:       getEnvAsBool("SECURITY_REQUIRE_AUTH", true),
			EnableRateLimit:   getEnvAsBool("SECURITY_ENABLE_RATE_LIMIT", true),
			RateLimitRequests: getEnvAsInt("SECURITY_RATE_LIMIT_REQUESTS", 100),
			RateLimitWindow:   getEnvAsInt("SECURITY_RATE_LIMIT_WINDOW", 3600), // 1 hour
		},
		LogLevel: getEnv("LOG_LEVEL", "info"),
	}

	return config, nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsInt(key string, defaultValue int) int {
	valueStr := getEnv(key, "")
	if value, err := strconv.Atoi(valueStr); err == nil {
		return value
	}
	return defaultValue
}

func getEnvAsInt64(key string, defaultValue int64) int64 {
	valueStr := getEnv(key, "")
	if value, err := strconv.ParseInt(valueStr, 10, 64); err == nil {
		return value
	}
	return defaultValue
}

func getEnvAsBool(key string, defaultValue bool) bool {
	valueStr := getEnv(key, "")
	if value, err := strconv.ParseBool(valueStr); err == nil {
		return value
	}
	return defaultValue
}

func (c *CORSConfig) GetAllowedOrigins() []string {
	if c.AllowedOrigins == "*" {
		return []string{"*"}
	}
	return strings.Split(c.AllowedOrigins, ",")
}