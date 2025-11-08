package middleware

import (
	"net/http"
	"strings"
	"time"

	"background-job-service/internal/domain/services"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// AuthMiddleware - Middleware xử lý authentication và authorization
// Cung cấp các chức năng: JWT token validation, user context, permission checking
type AuthMiddleware struct {
	jwtSecret         string                     // Secret key để sign/verify JWT tokens
	logger            *logger.Logger             // Logger để ghi log auth activities
	permissionService services.PermissionService // Service để check permissions
}

// Claims - JWT payload structure chứa thông tin user
// Được embed vào JWT token để identify user và role
type Claims struct {
	UserID               uuid.UUID `json:"user_id"`  // Unique identifier của user
	Username             string    `json:"username"` // Username của user
	RoleID               uuid.UUID `json:"role_id"`  // Role ID để xác định permissions
	jwt.RegisteredClaims           // Standard JWT claims (exp, iat, etc.)
}

// NewAuthMiddleware - Constructor để tạo AuthMiddleware mới
// Khởi tạo với JWT secret, logger và permission service
func NewAuthMiddleware(jwtSecret string, logger *logger.Logger, permService services.PermissionService) *AuthMiddleware {
	return &AuthMiddleware{
		jwtSecret:         jwtSecret,
		logger:            logger,
		permissionService: permService,
	}
}

// RequireAuth - Middleware function để require authentication
// Kiểm tra và validate JWT token trong Authorization header
// Set user context vào Gin context để sử dụng trong các handler
func (a *AuthMiddleware) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Lấy Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Authorization header is required",
			})
			c.Abort()
			return
		}

		// Extract token từ "Bearer <token>" format
		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Invalid authorization header format",
			})
			c.Abort()
			return
		}
		tokenString := tokenParts[1]

		// Parse và validate JWT token
		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(a.jwtSecret), nil
		})
		if err != nil || !token.Valid {
			a.logger.Warn("Invalid JWT token",
				zap.String("error", err.Error()),
				zap.String("client_ip", c.ClientIP()),
			)
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Invalid or expired token",
			})
			c.Abort()
			return
		}

		// Kiểm tra token expiration
		if claims.ExpiresAt != nil && time.Now().After(claims.ExpiresAt.Time) {
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Token has expired",
			})
			c.Abort()
			return
		}

		// Lưu user information vào Gin context để sử dụng trong handlers
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role_id", claims.RoleID)

		c.Next()
	}
}

// RequirePermission - Middleware để require specific permission
// Kiểm tra user có permission để thực hiện action trên resource hay không
// Sử dụng sau RequireAuth middleware để có user context
func (a *AuthMiddleware) RequirePermission(resource, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Đảm bảo user đã được authenticated
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Authentication required",
			})
			c.Abort()
			return
		}

		// For now, we'll implement basic role-based access
		// In a full implementation, you'd check user permissions from database
		roleID, exists := c.Get("role_id")
		if !exists {
			c.JSON(http.StatusForbidden, dto.ApiResponse[any]{
				Success: false,
				Error:   "Role information not found",
			})
			c.Abort()
			return
		}

		uid := userID.(uuid.UUID)
		rid := roleID.(uuid.UUID)

		// Log the permission check attempt
		a.logger.Info("Permission check",
			zap.String("user_id", uid.String()),
			zap.String("role_id", rid.String()),
			zap.String("resource", resource),
			zap.String("action", action),
		)

		// Check if the user has the required permission
		hasPermission, err := a.permissionService.HasPermission(c.Request.Context(), uid, rid, resource, action)
		if err != nil {
			a.logger.Error("Failed to check permission",
				zap.String("user_id", uid.String()),
				zap.String("resource", resource),
				zap.String("action", action),
				zap.Error(err),
			)
			c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
				Success: false,
				Error:   "Failed to check permission",
			})
			c.Abort()
			return
		}

		if !hasPermission {
			a.logger.Warn("Permission denied",
				zap.String("user_id", uid.String()),
				zap.String("resource", resource),
				zap.String("action", action),
			)
			c.JSON(http.StatusForbidden, dto.ApiResponse[any]{
				Success: false,
				Error:   "Permission denied",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

func (a *AuthMiddleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Next()
			return
		}

		// Try to parse token but don't fail if invalid
		tokenParts := strings.Split(authHeader, " ")
		if len(tokenParts) == 2 && tokenParts[0] == "Bearer" {
			tokenString := tokenParts[1]
			claims := &Claims{}
			token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
				return []byte(a.jwtSecret), nil
			})

			if err == nil && token.Valid && (claims.ExpiresAt == nil || time.Now().Before(claims.ExpiresAt.Time)) {
				c.Set("user_id", claims.UserID)
				c.Set("username", claims.Username)
				c.Set("role_id", claims.RoleID)
			}
		}

		c.Next()
	}
}

// Helper function to generate JWT token
func (a *AuthMiddleware) GenerateToken(userID uuid.UUID, username string, roleID uuid.UUID, expiry time.Duration) (string, error) {
	now := time.Now()
	claims := &Claims{
		UserID:   userID,
		Username: username,
		RoleID:   roleID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(a.jwtSecret))
}

// Helper function to get current user ID from context
func GetCurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	userID, exists := c.Get("user_id")
	if !exists {
		return uuid.Nil, false
	}

	if uid, ok := userID.(uuid.UUID); ok {
		return uid, true
	}

	return uuid.Nil, false
}

// Helper function to get current role ID from context
func GetCurrentRoleID(c *gin.Context) (uuid.UUID, bool) {
	roleID, exists := c.Get("role_id")
	if !exists {
		return uuid.Nil, false
	}

	if rid, ok := roleID.(uuid.UUID); ok {
		return rid, true
	}

	return uuid.Nil, false
}

// Helper function to get current username from context
func GetCurrentUsername(c *gin.Context) (string, bool) {
	username, exists := c.Get("username")
	if !exists {
		return "", false
	}

	if uname, ok := username.(string); ok {
		return uname, true
	}

	return "", false
}
