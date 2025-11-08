package middleware

import (
	"fmt"
	"net/http"

	"background-job-service/internal/domain/usecases"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/presentation/dto"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// JobProtectionMiddleware - Middleware để bảo vệ jobs đang running khỏi modification
// Prevent việc update hoặc delete jobs đang trong trạng thái RUNNING hoặc RETRYING
type JobProtectionMiddleware struct {
	jobUseCase *usecases.JobUseCase // Use case để check job status
	logger     *logger.Logger       // Logger để ghi log protection events
}

// NewJobProtectionMiddleware - Constructor để tạo JobProtectionMiddleware mới
func NewJobProtectionMiddleware(jobUseCase *usecases.JobUseCase, logger *logger.Logger) *JobProtectionMiddleware {
	return &JobProtectionMiddleware{
		jobUseCase: jobUseCase,
		logger:     logger,
	}
}

// PreventRunningJobModification - Middleware function để prevent modification của running jobs
// Luồng bảo vệ:
// 1. Chỉ áp dụng cho PUT và DELETE methods
// 2. Extract job ID từ URL params
// 3. Check job status qua JobUseCase
// 4. Block modification nếu job đang RUNNING hoặc RETRYING
// 5. Allow modification cho các status khác
func (jp *JobProtectionMiddleware) PreventRunningJobModification() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Chỉ kiểm tra cho PUT và DELETE methods (modification operations)
		method := c.Request.Method
		if method != "PUT" && method != "DELETE" {
			c.Next()
			return
		}

		// Lấy job ID từ URL parameter
		jobIDParam := c.Param("id")
		if jobIDParam == "" {
			// Cho endpoints không có specific job ID, cho phép tiếp tục
			c.Next()
			return
		}

		// Parse và validate job ID
		jobID, err := uuid.Parse(jobIDParam)
		if err != nil {
			c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
				Success: false,
				Error:   "Invalid job ID",
			})
			c.Abort()
			return
		}

		// Get job status
		job, err := jp.jobUseCase.GetJob(c.Request.Context(), jobID)
		if err != nil {
			c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
				Success: false,
				Error:   "Job not found",
			})
			c.Abort()
			return
		}
		// Check if job can be modified
		canModify := job.CanBeModified()
		if !canModify {
			userID, _ := GetCurrentUserID(c)

			jp.logger.Warn("Cố gắng sửa đổi job đang chạy bị từ chối",
				zap.String("user_id", userID.String()),
				zap.String("job_id", jobID.String()),
				zap.String("job_name", job.Name),
				zap.String("job_status", string(job.Status)),
				zap.String("method", method),
				zap.String("endpoint", c.Request.URL.Path),
			)

			action := "sửa đổi"
			actionEng := "modified"
			if method == "DELETE" {
				action = "xóa"
				actionEng = "deleted"
			}

			errorMessage := fmt.Sprintf("Job '%s' không thể %s khi đang chạy (Trạng thái: %s)",
				job.Name, action, string(job.Status))

			c.JSON(http.StatusConflict, dto.ApiResponse[any]{
				Success: false,
				Error:   fmt.Sprintf("Job cannot be %s while it is running", actionEng),
				Message: errorMessage,
			})
			c.Abort()
			return
		}
		jp.logger.Info("Cho phép sửa đổi job",
			zap.String("job_id", jobID.String()),
			zap.String("job_name", job.Name),
			zap.String("job_status", string(job.Status)),
			zap.String("method", method),
		)

		c.Next()
	}
}
