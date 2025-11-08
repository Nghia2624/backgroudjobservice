// Package repositories chứa các interface definitions cho data access layer
package repositories

import (
	"context"
	"time"

	"background-job-service/internal/domain/entities"

	"github.com/google/uuid"
)

// BackgroundJobRepository - Interface định nghĩa các operations cho job data access
// Cung cấp các method CRUD và query operations cho background jobs
type BackgroundJobRepository interface {
	// Create - Tạo job mới trong database
	Create(ctx context.Context, job *entities.BackgroundJob) error

	// GetByID - Lấy job theo ID với eager loading relationships
	GetByID(ctx context.Context, id uuid.UUID) (*entities.BackgroundJob, error)

	// GetByName - Lấy job theo tên (unique constraint)
	GetByName(ctx context.Context, name string) (*entities.BackgroundJob, error)

	// Update - Cập nhật thông tin job
	Update(ctx context.Context, job *entities.BackgroundJob) error

	// Delete - Xóa job (soft delete)
	Delete(ctx context.Context, id uuid.UUID) error

	// List - Lấy danh sách jobs với filtering và pagination
	List(ctx context.Context, filter JobFilter) ([]*entities.BackgroundJob, int64, error)

	// GetActiveJobs - Lấy tất cả jobs đang active để scheduling
	GetActiveJobs(ctx context.Context) ([]*entities.BackgroundJob, error)

	// GetJobsByUser - Lấy jobs của user cụ thể với pagination
	GetJobsByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*entities.BackgroundJob, int64, error)

	// UpdateStatus - Cập nhật status của job
	UpdateStatus(ctx context.Context, jobID uuid.UUID, status entities.JobStatus) error

	// UpdateLastExecution - Cập nhật thời gian thực thi cuối cùng
	UpdateLastExecution(ctx context.Context, jobID uuid.UUID, executedAt time.Time) error

	// UpdateNextExecution - Cập nhật thời gian thực thi tiếp theo
	UpdateNextExecution(ctx context.Context, jobID uuid.UUID, nextAt time.Time) error

	// CheckDuplicateJob - Kiểm tra job duplicate để tránh tạo job trùng lặp
	CheckDuplicateJob(ctx context.Context, name, schedule, endpoint string, inputData entities.JobData, excludeID *uuid.UUID) (bool, error)
}

// JobExecutionRepository - Interface định nghĩa các operations cho job execution tracking
// Cung cấp các method để track và manage execution instances của jobs
type JobExecutionRepository interface {
	// Create - Tạo execution record mới
	Create(ctx context.Context, execution *entities.JobExecution) error

	// GetByID - Lấy execution record theo ID
	GetByID(ctx context.Context, id uuid.UUID) (*entities.JobExecution, error)

	// Update - Cập nhật execution record
	Update(ctx context.Context, execution *entities.JobExecution) error
	// Delete - Xóa execution record
	Delete(ctx context.Context, id uuid.UUID) error

	// GetByJobID - Lấy danh sách executions của job cụ thể với pagination
	GetByJobID(ctx context.Context, jobID uuid.UUID, limit, offset int) ([]*entities.JobExecution, int64, error)
	// GetRunningExecutions - Lấy tất cả executions đang chạy
	GetRunningExecutions(ctx context.Context) ([]*entities.JobExecution, error)

	// GetStuckExecutions - Lấy tất cả executions bị stuck (chạy quá timeout)
	GetStuckExecutions(ctx context.Context, stuckTimeout time.Duration) ([]*entities.JobExecution, error)

	// UpdateStatus - Cập nhật status của execution
	UpdateStatus(ctx context.Context, executionID uuid.UUID, status entities.JobStatus) error

	// GetExecutionStats - Lấy thống kê execution của job trong khoảng thời gian
	GetExecutionStats(ctx context.Context, jobID uuid.UUID, from, to time.Time) (*ExecutionStats, error)

	// GetStatistics - Lấy thống kê tổng thể về executions
	GetStatistics(ctx context.Context, startTime, endTime time.Time) (*ExecutionStatistics, error)
}

// JobLogRepository - Interface định nghĩa các operations cho job log management
// Cung cấp các method để lưu trữ và truy vấn execution logs
type JobLogRepository interface {
	// Create - Tạo log entry mới
	Create(ctx context.Context, log *entities.JobLog) error

	// GetByExecutionID - Lấy logs của execution cụ thể với pagination
	GetByExecutionID(ctx context.Context, executionID uuid.UUID, limit, offset int) ([]*entities.JobLog, int64, error)

	// DeleteOldLogs - Xóa logs cũ để cleanup storage
	DeleteOldLogs(ctx context.Context, olderThan time.Time) error

	// GetLogsByLevel - Lấy logs theo level (INFO, WARN, ERROR, DEBUG)
	GetLogsByLevel(ctx context.Context, executionID uuid.UUID, level string) ([]*entities.JobLog, error)
}

// Filter and utility types - Các struct hỗ trợ filtering và query

// JobFilter - Struct chứa các tiêu chí filter cho job queries
type JobFilter struct {
	Status    *entities.JobStatus // Filter theo job status (optional)
	JobType   *entities.JobType   // Filter theo job type (optional)
	CreatedBy *uuid.UUID          // Filter theo creator user ID (optional)
	IsActive  *bool               // Filter theo active status (optional)
	Search    string              // Search term để tìm kiếm theo name/description (optional)
	Limit     int                 // Số lượng records tối đa trả về
	Offset    int                 // Offset cho pagination
}

// ExecutionStats - Struct chứa thống kê execution của một job cụ thể
type ExecutionStats struct {
	TotalExecutions int64      `json:"total_executions"`  // Tổng số lần thực thi
	SuccessfulRuns  int64      `json:"successful_runs"`   // Số lần thực thi thành công
	FailedRuns      int64      `json:"failed_runs"`       // Số lần thực thi thất bại
	AverageDuration int64      `json:"average_duration"`  // Thời gian trung bình (milliseconds)
	LastExecutionAt *time.Time `json:"last_execution_at"` // Thời gian thực thi cuối cùng
	SuccessRate     float64    `json:"success_rate"`      // Tỷ lệ thành công (%)
}

// ExecutionStatistics - Struct chứa thống kê tổng thể về tất cả executions trong hệ thống
type ExecutionStatistics struct {
	TotalExecutions      int64 `json:"total_executions"`       // Tổng số executions
	SuccessfulExecutions int64 `json:"successful_executions"`  // Số executions thành công
	FailedExecutions     int64 `json:"failed_executions"`      // Số executions thất bại
	AverageExecutionTime int64 `json:"average_execution_time"` // Thời gian thực thi trung bình (milliseconds)
}
