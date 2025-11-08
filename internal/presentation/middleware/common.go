// Package middleware chứa các common middleware components cho HTTP request processing
// Bao gồm logging, CORS, và error handling middleware components
package middleware

import (
	"time"

	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"

	"github.com/gin-gonic/gin"
)

// LoggingMiddleware - Middleware để log tất cả HTTP requests với performance metrics
// Ghi lại method, path, user ID, status code, và response time cho monitoring
func LoggingMiddleware(logger *logger.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		// Lấy user ID từ authentication context nếu có
		userID := ""
		if uid, exists := c.Get("user_id"); exists {
			userID = uid.(string)
		}

		c.Next() // Thực thi request handler

		// Tính toán processing time cho performance monitoring
		duration := time.Since(start).Milliseconds()

		// Lấy response status code từ response writer
		statusCode := c.Writer.Status()

		// Ghi log request với all context information cho audit trail
		logger.LogAPIRequest(method, path, userID, statusCode, duration)
	}
}

// CORSMiddleware - Middleware để xử lý Cross-Origin Resource Sharing (CORS)
// Cho phép API được access từ web browsers với different domains
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Set CORS headers để cho phép cross-origin requests
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Header("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")

		// Handle preflight OPTIONS requests từ browser
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// ErrorHandlingMiddleware - Middleware để xử lý panic và unexpected errors
// Catch tất cả panic trong request handlers và trả về standardized error response
func ErrorHandlingMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		// Trả về standard error response format khi có panic
		c.JSON(500, dto.ApiResponse[any]{
			Success: false,
			Error:   "Internal server error",
		})
	})
}

// SecurityHeadersMiddleware - Middleware để set security headers cho response
// Thêm các HTTP security headers để protect against common web vulnerabilities
func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Prevent MIME type sniffing attacks
		c.Header("X-Content-Type-Options", "nosniff")
		// Prevent page được embed trong iframe (clickjacking protection)
		c.Header("X-Frame-Options", "DENY")
		// Enable XSS protection trong browser
		c.Header("X-XSS-Protection", "1; mode=block")
		// Force HTTPS connections với HSTS header
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		c.Next()
	}
}
