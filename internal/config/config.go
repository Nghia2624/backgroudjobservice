// Package config xử lý việc tải cấu hình ứng dụng từ environment variables
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config struct chứa toàn bộ cấu hình ứng dụng
type Config struct {
	Server   ServerConfig   // Cấu hình HTTP server
	Database DatabaseConfig // Cấu hình database PostgreSQL
	Redis    RedisConfig    // Cấu hình Redis cache
	JWT      JWTConfig      // Cấu hình JWT authentication
	Logger   LoggerConfig   // Cấu hình logging
}

// ServerConfig cấu hình HTTP server
type ServerConfig struct {
	Port string // Port để chạy HTTP server
}

// DatabaseConfig cấu hình kết nối PostgreSQL
type DatabaseConfig struct {
	URL string // Connection string cho PostgreSQL
}

// RedisConfig cấu hình kết nối Redis
type RedisConfig struct {
	URL string // Connection string cho Redis
}

// JWTConfig cấu hình JSON Web Token
type JWTConfig struct {
	Secret string        // Secret key để sign JWT
	Expiry time.Duration // Thời gian hết hạn của JWT
}

// LoggerConfig cấu hình logging system
type LoggerConfig struct {
	Level string // Log level (debug, info, warn, error)
	File  string // Đường dẫn file log
}

// Load tải cấu hình từ .env file và environment variables
func Load() (*Config, error) {
	// Thử tải .env file, không bắt buộc phải có
	if err := godotenv.Load(); err != nil {
		// It's ok if .env file doesn't exist
		fmt.Println("No .env file found, using environment variables")
	}

	// Parse JWT expiry time từ string
	jwtExpiry, err := time.ParseDuration(getEnv("JWT_EXPIRY", "24h"))
	if err != nil {
		jwtExpiry = 24 * time.Hour
	}

	// Build database URL from individual components or use complete URL
	databaseURL := getEnv("DATABASE_URL", "")
	if databaseURL == "" {
		// Build from individual components
		dbHost := getEnv("DB_HOST", "localhost")
		dbPort := getEnv("DB_PORT", "5432")
		dbName := getEnv("DB_NAME", "background_job_service")
		dbUser := getEnv("DB_USER", "postgres")
		dbPassword := getEnv("DB_PASSWORD", "nghia123")
		dbSSLMode := getEnv("DB_SSL_MODE", "disable")

		databaseURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
			dbUser, dbPassword, dbHost, dbPort, dbName, dbSSLMode)
	}

	// Build Redis URL from individual components or use complete URL
	redisURL := getEnv("REDIS_URL", "")
	if redisURL == "" {
		redisHost := getEnv("REDIS_HOST", "localhost")
		redisPort := getEnv("REDIS_PORT", "6379")
		redisPassword := getEnv("REDIS_PASSWORD", "")

		if redisPassword != "" {
			redisURL = fmt.Sprintf("redis://:%s@%s:%s", redisPassword, redisHost, redisPort)
		} else {
			redisURL = fmt.Sprintf("redis://%s:%s", redisHost, redisPort)
		}
	}

	return &Config{
		Server: ServerConfig{
			Port: getEnv("SERVER_PORT", getEnv("PORT", "8080")),
		},
		Database: DatabaseConfig{
			URL: databaseURL,
		},
		Redis: RedisConfig{
			URL: redisURL,
		},
		JWT: JWTConfig{
			Secret: getEnv("JWT_SECRET", "your-super-secret-jwt-key-here-make-it-long-and-random"),
			Expiry: jwtExpiry,
		},
		Logger: LoggerConfig{
			Level: getEnv("LOG_LEVEL", "info"),
			File:  getEnv("LOG_FILE", "logs/app.log"),
		},
	}, nil
}

// getEnv lấy environment variable với default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsInt lấy environment variable dạng integer
func getEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// getEnvAsBool lấy environment variable dạng boolean
func getEnvAsBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}
