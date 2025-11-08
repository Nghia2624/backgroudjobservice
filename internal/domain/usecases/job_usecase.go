package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"
	"background-job-service/internal/infrastructure/scheduler"
	"background-job-service/internal/presentation/dto"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

// Domain error definitions cho better error handling và consistent error messages
var (
	ErrJobNotFound           = errors.New("job not found")
	ErrJobCannotBeModified   = errors.New("job cannot be modified while running")
	ErrJobCannotBeDeleted    = errors.New("job cannot be deleted while running")
	ErrInvalidCronExpression = errors.New("invalid cron expression")
	ErrDuplicateJob          = errors.New("duplicate job")
	ErrJobAlreadyRunning     = errors.New("job is already running")
	ErrJobNotExecutable      = errors.New("job is not executable")
)

// JobStatistics - Aggregate statistics về job performance và system metrics
// Sử dụng cho monitoring dashboard và reporting
type JobStatistics struct {
	TotalJobs            int64     `json:"total_jobs"`             // Tổng số jobs trong hệ thống
	ActiveJobs           int64     `json:"active_jobs"`            // Jobs đang active (PENDING, RUNNING)
	InactiveJobs         int64     `json:"inactive_jobs"`          // Jobs inactive (COMPLETED, FAILED, CANCELLED)
	RunningJobs          int64     `json:"running_jobs"`           // Jobs đang running hiện tại
	TotalExecutions      int64     `json:"total_executions"`       // Tổng số lần execution
	SuccessfulExecutions int64     `json:"successful_executions"`  // Số executions thành công
	FailedExecutions     int64     `json:"failed_executions"`      // Số executions thất bại
	AverageExecutionTime int64     `json:"average_execution_time"` // Thời gian execution trung bình (ms)
	PeriodStart          time.Time `json:"period_start"`           // Thời gian bắt đầu period
	PeriodEnd            time.Time `json:"period_end"`             // Thời gian kết thúc period
}

// Logger interface để dependency injection và testing
// Abstraction cho logging operations để tách coupling với concrete logger
type Logger interface {
	LogJobModificationAttempt(jobID, jobName, currentStatus, userID string, allowed bool)
	LogJobScheduled(jobID, jobName, schedule, nextExecution string)
	LogJobError(jobID, jobName, errorMessage string)
	LogSystemEvent(event, message string, metadata map[string]interface{})
}

// JobUseCase - Central business logic component cho job management
// Chứa tất cả business rules và workflows liên quan đến background jobs
// Coordinate giữa repository layer và scheduler infrastructure
type JobUseCase struct {
	jobRepo       repositories.BackgroundJobRepository // Repository để job data access
	executionRepo repositories.JobExecutionRepository  // Repository để execution tracking
	scheduler     *scheduler.Scheduler                 // Scheduler để job execution management
	logger        Logger                               // Logger để audit và monitoring
	cronParser    cron.Parser                          // Singleton cron parser để validate expressions
}

func NewJobUseCase(
	jobRepo repositories.BackgroundJobRepository,
	executionRepo repositories.JobExecutionRepository,
	scheduler *scheduler.Scheduler,
	logger Logger,
) *JobUseCase {
	return &JobUseCase{
		jobRepo:       jobRepo,
		executionRepo: executionRepo,
		scheduler:     scheduler,
		logger:        logger,
		cronParser:    cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow), // Singleton parser
	}
}

// canJobBeModified checks if a job can be modified based on its current state
func (juc *JobUseCase) canJobBeModified(job *entities.BackgroundJob) bool {
	// Sử dụng method từ entity để đảm bảo logic nhất quán
	return job.CanBeModified()
}

// canJobBeDeleted checks if a job can be deleted based on its current state
func (juc *JobUseCase) canJobBeDeleted(job *entities.BackgroundJob) bool {
	// Sử dụng method từ entity để đảm bảo logic nhất quán
	return job.CanBeDeleted()
}

func (juc *JobUseCase) CreateJob(ctx context.Context, job *entities.BackgroundJob) error {
	// Validate cron expression
	cronParser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	if _, err := cronParser.Parse(job.Schedule); err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Cron expression không hợp lệ: %s", err.Error()))
		return fmt.Errorf("invalid cron expression: %w", err)
	}
	// Check for duplicate job using repository method for better accuracy
	isDuplicate, err := juc.jobRepo.CheckDuplicateJob(ctx, job.Name, job.Schedule, job.Endpoint, job.InputData, nil)
	if err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Lỗi kiểm tra trùng lặp: %s", err.Error()))
		return fmt.Errorf("failed to check for duplicates: %w", err)
	}

	if isDuplicate {
		juc.logger.LogJobError(job.ID.String(), job.Name, "Job trùng lặp tên, lịch, endpoint và input_data")
		return errors.New("job with same name, schedule, endpoint and input_data already exists")
	}

	// Calculate next execution time
	schedule, err := cronParser.Parse(job.Schedule)
	if err != nil {
		return fmt.Errorf("failed to parse cron expression: %w", err)
	}
	nextTime := schedule.Next(time.Now())
	job.NextExecutionAt = &nextTime

	// Create job
	if err := juc.jobRepo.Create(ctx, job); err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Lỗi tạo job: %s", err.Error()))
		return fmt.Errorf("failed to create job: %w", err)
	}

	// Log successful creation
	juc.logger.LogJobScheduled(job.ID.String(), job.Name, job.Schedule, nextTime.Format(time.RFC3339))

	// Add to scheduler if active
	if job.IsActive {
		if err := juc.scheduler.ScheduleJob(ctx, job); err != nil {
			juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Lỗi thêm vào scheduler: %s", err.Error()))
			// Log error but don't fail the creation
			// The job can be rescheduled later
		} else {
			juc.logger.LogSystemEvent("job_scheduled", fmt.Sprintf("Job %s đã được thêm vào scheduler", job.Name), map[string]interface{}{
				"job_id":   job.ID.String(),
				"job_name": job.Name,
				"schedule": job.Schedule,
			})
		}
	}

	return nil
}

func (juc *JobUseCase) GetJob(ctx context.Context, id uuid.UUID) (*entities.BackgroundJob, error) {
	job, err := juc.jobRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("job not found: %w", err)
	}
	return job, nil
}

func (juc *JobUseCase) UpdateJob(ctx context.Context, job *entities.BackgroundJob, userID string) error {
	// Check if job exists
	existingJob, err := juc.jobRepo.GetByID(ctx, job.ID)
	if err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, "Job không tồn tại khi cập nhật")
		return ErrJobNotFound
	}

	// Check if job can be modified - Enhanced protection logic
	canModify := juc.canJobBeModified(existingJob)
	juc.logger.LogJobModificationAttempt(
		existingJob.ID.String(),
		existingJob.Name,
		string(existingJob.Status),
		userID,
		canModify,
	)

	if !canModify {
		return ErrJobCannotBeModified
	}

	// Validate cron expression if changed
	if job.Schedule != existingJob.Schedule {
		cronParser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
		if _, err := cronParser.Parse(job.Schedule); err != nil {
			juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Cron expression không hợp lệ: %s", err.Error()))
			return fmt.Errorf("invalid cron expression: %w", err)
		}

		// Calculate new next execution time
		schedule, err := cronParser.Parse(job.Schedule)
		if err != nil {
			return fmt.Errorf("failed to parse cron expression: %w", err)
		}
		nextTime := schedule.Next(time.Now())
		job.NextExecutionAt = &nextTime
	} // Check for duplicates if name, schedule, endpoint, or input_data changed
	if job.Name != existingJob.Name || job.Schedule != existingJob.Schedule ||
		job.Endpoint != existingJob.Endpoint {

		isDuplicate, err := juc.jobRepo.CheckDuplicateJob(ctx, job.Name, job.Schedule, job.Endpoint, job.InputData, &job.ID)
		if err != nil {
			return fmt.Errorf("failed to check for duplicates: %w", err)
		}

		if isDuplicate {
			juc.logger.LogJobError(job.ID.String(), job.Name, "Job trùng lặp tên, lịch, endpoint và input_data")
			return errors.New("job with same name, schedule, endpoint and input_data already exists")
		}
	}

	// Update job
	if err := juc.jobRepo.Update(ctx, job); err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Lỗi cập nhật job: %s", err.Error()))
		return fmt.Errorf("failed to update job: %w", err)
	}

	// Update scheduler
	juc.scheduler.UnscheduleJob(job.ID)

	if job.IsActive {
		if err := juc.scheduler.ScheduleJob(ctx, job); err != nil {
			// Log error but don't fail the update
		}
	}

	return nil
}

func (juc *JobUseCase) DeleteJob(ctx context.Context, id uuid.UUID, userID string) error {
	// Check if job exists
	job, err := juc.jobRepo.GetByID(ctx, id)
	if err != nil {
		juc.logger.LogJobError(id.String(), "Unknown", "Job không tồn tại khi xóa")
		return ErrJobNotFound
	}

	// Check if job can be deleted - Enhanced protection
	canDelete := juc.canJobBeDeleted(job)
	juc.logger.LogJobModificationAttempt(
		job.ID.String(),
		job.Name,
		string(job.Status),
		userID,
		canDelete,
	)

	if !canDelete {
		return ErrJobCannotBeDeleted
	}

	// Remove from scheduler first
	juc.scheduler.UnscheduleJob(id)
	juc.logger.LogSystemEvent("job_unscheduled", fmt.Sprintf("Job %s đã được gỡ khỏi scheduler", job.Name), map[string]interface{}{
		"job_id":     job.ID.String(),
		"job_name":   job.Name,
		"deleted_by": userID,
	})

	// Delete job
	if err := juc.jobRepo.Delete(ctx, id); err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Lỗi xóa job: %s", err.Error()))
		return fmt.Errorf("failed to delete job: %w", err)
	}

	juc.logger.LogSystemEvent("job_deleted", fmt.Sprintf("Job %s đã được xóa", job.Name), map[string]interface{}{
		"job_id":     job.ID.String(),
		"job_name":   job.Name,
		"deleted_by": userID,
	})

	return nil
}

func (juc *JobUseCase) ListJobs(ctx context.Context, filter repositories.JobFilter) ([]*entities.BackgroundJob, int64, error) {
	return juc.jobRepo.List(ctx, filter)
}

func (juc *JobUseCase) GetJobsByUser(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*entities.BackgroundJob, int64, error) {
	return juc.jobRepo.GetJobsByUser(ctx, userID, limit, offset)
}

func (juc *JobUseCase) ExecuteJobManually(ctx context.Context, id uuid.UUID, userID string) error {
	// Check if job exists and is executable
	job, err := juc.jobRepo.GetByID(ctx, id)
	if err != nil {
		juc.logger.LogJobError(id.String(), "Unknown", "Job không tồn tại khi thực thi thủ công")
		return errors.New("job not found")
	}

	if !job.IsExecutable() {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Job không thể thực thi - Trạng thái: %s", string(job.Status)))
		return fmt.Errorf("job '%s' is not executable - Status: %s", job.Name, string(job.Status))
	}

	// Check if job is already running
	if job.Status == entities.JobStatusRunning {
		juc.logger.LogJobError(job.ID.String(), job.Name, "Job đã đang chạy")
		return fmt.Errorf("job '%s' is already running", job.Name)
	}

	juc.logger.LogSystemEvent("manual_job_execution", fmt.Sprintf("Thực thi thủ công job %s", job.Name), map[string]interface{}{
		"job_id":         job.ID.String(),
		"job_name":       job.Name,
		"executed_by":    userID,
		"execution_type": "manual",
	})

	// Execute job through scheduler
	if err := juc.scheduler.ExecuteJobNow(ctx, id); err != nil {
		juc.logger.LogJobError(job.ID.String(), job.Name, fmt.Sprintf("Lỗi thực thi thủ công: %s", err.Error()))
		return fmt.Errorf("failed to execute job manually: %w", err)
	}

	return nil
}

func (juc *JobUseCase) GetExecutionsByJob(ctx context.Context, jobID uuid.UUID, limit, offset int) ([]*entities.JobExecution, int64, error) {
	return juc.executionRepo.GetByJobID(ctx, jobID, limit, offset)
}

func (juc *JobUseCase) GetJobStatistics(ctx context.Context, startTime, endTime *time.Time) (*JobStatistics, error) {
	// Default to last 30 days if no time range provided
	if startTime == nil {
		defaultStart := time.Now().AddDate(0, 0, -30)
		startTime = &defaultStart
	}
	if endTime == nil {
		defaultEnd := time.Now()
		endTime = &defaultEnd
	}

	// Get job counts
	allJobs, totalJobs, err := juc.jobRepo.List(ctx, repositories.JobFilter{Limit: 10000})
	if err != nil {
		return nil, fmt.Errorf("failed to get job statistics: %w", err)
	}

	var activeJobs, inactiveJobs, runningJobs int64
	for _, job := range allJobs {
		if job.IsActive {
			activeJobs++
		} else {
			inactiveJobs++
		}
		if job.Status == entities.JobStatusRunning {
			runningJobs++
		}
	}

	// Get execution statistics
	executionStats, err := juc.executionRepo.GetStatistics(ctx, *startTime, *endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get execution statistics: %w", err)
	}

	return &JobStatistics{
		TotalJobs:            totalJobs,
		ActiveJobs:           activeJobs,
		InactiveJobs:         inactiveJobs,
		RunningJobs:          runningJobs,
		TotalExecutions:      executionStats.TotalExecutions,
		SuccessfulExecutions: executionStats.SuccessfulExecutions,
		FailedExecutions:     executionStats.FailedExecutions,
		AverageExecutionTime: executionStats.AverageExecutionTime,
		PeriodStart:          *startTime,
		PeriodEnd:            *endTime,
	}, nil
}

func (juc *JobUseCase) GetRunningJobs(ctx context.Context) ([]string, error) {
	return juc.scheduler.GetRunningJobs(), nil
}

// UpdateJobFromRequest updates a job from a DTO request with change tracking
func (juc *JobUseCase) UpdateJobFromRequest(ctx context.Context, jobID uuid.UUID, req dto.UpdateJobRequest, userID string) (*entities.BackgroundJob, map[string]interface{}, error) {
	// Get existing job first
	existingJob, err := juc.jobRepo.GetByID(ctx, jobID)
	if err != nil {
		juc.logger.LogJobError(jobID.String(), "Unknown", "Job không tồn tại khi cập nhật")
		return nil, nil, ErrJobNotFound
	}

	// Check if job can be modified - Enhanced protection logic
	canModify := juc.canJobBeModified(existingJob)
	juc.logger.LogJobModificationAttempt(
		existingJob.ID.String(),
		existingJob.Name,
		string(existingJob.Status),
		userID,
		canModify,
	)

	if !canModify {
		return nil, nil, ErrJobCannotBeModified
	}

	// Track old values for audit logging
	oldValues := map[string]interface{}{
		"name":        existingJob.Name,
		"description": existingJob.Description,
		"schedule":    existingJob.Schedule,
		"job_type":    existingJob.JobType,
		"endpoint":    existingJob.Endpoint,
		"method":      existingJob.Method,
		"headers":     existingJob.Headers,
		"input_data":  existingJob.InputData,
		"is_active":   existingJob.IsActive,
	}

	// Apply updates from request
	updatedJob := *existingJob // Create copy

	if req.Name != "" {
		updatedJob.Name = req.Name
	}
	if req.Description != "" {
		updatedJob.Description = req.Description
	}
	if req.Schedule != "" {
		updatedJob.Schedule = req.Schedule
	}
	if req.JobType != "" {
		updatedJob.JobType = req.JobType
	}
	if req.Endpoint != "" {
		updatedJob.Endpoint = req.Endpoint
	}
	if req.Method != "" {
		updatedJob.Method = req.Method
	}
	if req.Headers != nil {
		updatedJob.Headers = req.Headers
	}
	if req.InputData != nil {
		updatedJob.InputData = req.InputData
	}
	if req.IsActive != nil {
		updatedJob.IsActive = *req.IsActive
	}

	// Validate cron expression if changed
	if updatedJob.Schedule != existingJob.Schedule {
		if _, err := juc.cronParser.Parse(updatedJob.Schedule); err != nil {
			juc.logger.LogJobError(updatedJob.ID.String(), updatedJob.Name, fmt.Sprintf("Cron expression không hợp lệ: %s", err.Error()))
			return nil, nil, ErrInvalidCronExpression
		}

		// Calculate new next execution time
		schedule, err := juc.cronParser.Parse(updatedJob.Schedule)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to parse cron expression: %w", err)
		}
		nextTime := schedule.Next(time.Now())
		updatedJob.NextExecutionAt = &nextTime
	}

	// Check for duplicates if key fields changed
	if updatedJob.Name != existingJob.Name || updatedJob.Schedule != existingJob.Schedule ||
		updatedJob.Endpoint != existingJob.Endpoint {
		isDuplicate, err := juc.jobRepo.CheckDuplicateJob(ctx, updatedJob.Name, updatedJob.Schedule, updatedJob.Endpoint, updatedJob.InputData, &updatedJob.ID)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to check for duplicates: %w", err)
		}

		if isDuplicate {
			juc.logger.LogJobError(updatedJob.ID.String(), updatedJob.Name, "Job trùng lặp tên, lịch, endpoint và input_data")
			return nil, nil, ErrDuplicateJob
		}
	}

	// Update job
	if err := juc.jobRepo.Update(ctx, &updatedJob); err != nil {
		juc.logger.LogJobError(updatedJob.ID.String(), updatedJob.Name, fmt.Sprintf("Lỗi cập nhật job: %s", err.Error()))
		return nil, nil, fmt.Errorf("failed to update job: %w", err)
	}

	// Update scheduler
	juc.scheduler.UnscheduleJob(updatedJob.ID)

	if updatedJob.IsActive {
		if err := juc.scheduler.ScheduleJob(ctx, &updatedJob); err != nil {
			// Log error but don't fail the update
			juc.logger.LogJobError(updatedJob.ID.String(), updatedJob.Name, fmt.Sprintf("Lỗi cập nhật scheduler: %s", err.Error()))
		}
	}

	juc.logger.LogSystemEvent("job_updated", fmt.Sprintf("Job %s đã được cập nhật", updatedJob.Name), map[string]interface{}{
		"job_id":     updatedJob.ID.String(),
		"job_name":   updatedJob.Name,
		"updated_by": userID,
	})

	return &updatedJob, oldValues, nil
}
