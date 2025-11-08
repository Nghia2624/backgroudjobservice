package middleware

import (
	"net/http"

	"background-job-service/internal/domain/usecases"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// OwnershipMiddleware - Middleware để kiểm tra quyền sở hữu resource
// Đảm bảo user chỉ có thể truy cập vào jobs mà họ tạo ra hoặc có quyền quản lý
type OwnershipMiddleware struct {
	jobUseCase *usecases.JobUseCase // Use case để truy vấn job information
	logger     *logger.Logger       // Logger để ghi log access attempts
}

// NewOwnershipMiddleware - Constructor để tạo OwnershipMiddleware mới
func NewOwnershipMiddleware(jobUseCase *usecases.JobUseCase, logger *logger.Logger) *OwnershipMiddleware {
	return &OwnershipMiddleware{
		jobUseCase: jobUseCase,
		logger:     logger,
	}
}

// RequireJobOwnership - Middleware function để check job ownership
// Luồng kiểm tra:
// 1. Extract user ID và role ID từ JWT context
// 2. Kiểm tra nếu user là admin thì bypass ownership check
// 3. Lấy job ID từ URL params
// 4. Verify job ownership qua JobUseCase
// 5. Allow/deny access dựa trên ownership result
func (o *OwnershipMiddleware) RequireJobOwnership() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Lấy thông tin user hiện tại từ JWT context
		userID, exists := GetCurrentUserID(c)
		if !exists {
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Authentication required",
			})
			c.Abort()
			return
		}

		roleID, exists := GetCurrentRoleID(c)
		if !exists {
			c.JSON(http.StatusForbidden, dto.ApiResponse[any]{
				Success: false,
				Error:   "Role information not found",
			})
			c.Abort()
			return
		}

		// Admin role có quyền truy cập tất cả jobs (bypass ownership check)
		if o.isAdminRole(roleID) {
			o.logger.Info("Admin access granted for job operation",
				zap.String("user_id", userID.String()),
				zap.String("role_id", roleID.String()),
				zap.String("endpoint", c.Request.URL.Path),
			)
			c.Next()
			return
		}

		// Get job ID from URL parameter
		jobIDParam := c.Param("id")
		if jobIDParam == "" {
			// For endpoints without specific job ID, proceed to controller
			c.Next()
			return
		}

		jobID, err := uuid.Parse(jobIDParam)
		if err != nil {
			c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
				Success: false,
				Error:   "Invalid job ID",
			})
			c.Abort()
			return
		}

		// Check job ownership
		job, err := o.jobUseCase.GetJob(c.Request.Context(), jobID)
		if err != nil {
			c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
				Success: false,
				Error:   "Job not found",
			})
			c.Abort()
			return
		}

		// Check if user owns the job
		if job.CreatedBy != userID {
			o.logger.Warn("Job ownership violation",
				zap.String("user_id", userID.String()),
				zap.String("job_id", jobID.String()),
				zap.String("job_owner", job.CreatedBy.String()),
				zap.String("endpoint", c.Request.URL.Path),
			)

			c.JSON(http.StatusForbidden, dto.ApiResponse[any]{
				Success: false,
				Error:   "You can only access your own jobs",
			})
			c.Abort()
			return
		}

		o.logger.Info("Job ownership verified",
			zap.String("user_id", userID.String()),
			zap.String("job_id", jobID.String()),
			zap.String("endpoint", c.Request.URL.Path),
		)

		c.Next()
	}
}

// Helper function to check if role is admin
func (o *OwnershipMiddleware) isAdminRole(roleID uuid.UUID) bool {
	// Check if role is admin - using the actual admin role ID from database
	adminRoleID := "550e8400-e29b-41d4-a716-446655440001" // admin role from database schema
	return roleID.String() == adminRoleID
}

// RequireJobOwnershipForListing ensures users only see their own jobs unless admin
func (o *OwnershipMiddleware) RequireJobOwnershipForListing() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := GetCurrentUserID(c)
		if !exists {
			c.JSON(http.StatusUnauthorized, dto.ApiResponse[any]{
				Success: false,
				Error:   "Authentication required",
			})
			c.Abort()
			return
		}

		roleID, exists := GetCurrentRoleID(c)
		if !exists {
			c.JSON(http.StatusForbidden, dto.ApiResponse[any]{
				Success: false,
				Error:   "Role information not found",
			})
			c.Abort()
			return
		}

		// If not admin, add user_id filter to query parameters
		if !o.isAdminRole(roleID) {
			// Add user_id to query params to filter jobs
			c.Set("filter_user_id", userID.String())

			o.logger.Info("Adding user filter for job listing",
				zap.String("user_id", userID.String()),
			)
		} else {
			o.logger.Info("Admin listing all jobs",
				zap.String("user_id", userID.String()),
			)
		}

		c.Next()
	}
}
