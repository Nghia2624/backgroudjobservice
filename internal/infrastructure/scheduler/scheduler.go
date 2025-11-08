package scheduler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/infrastructure/redis"

	"github.com/go-co-op/gocron"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// JobExecutor - Interface để execute các loại job khác nhau
// Implement để handle HTTP requests, database operations, script execution
type JobExecutor interface {
	ExecuteJob(ctx context.Context, job *entities.BackgroundJob) (*entities.JobData, error)
}

// Scheduler - Core component quản lý và thực thi background jobs
// Sử dụng gocron để handle cron scheduling và concurrent job execution
// Tích hợp với Redis cache để prevent duplicate executions
type Scheduler struct {
	scheduler        *gocron.Scheduler                    // Cron scheduler để schedule jobs
	jobRepo          repositories.BackgroundJobRepository // Repository để truy cập job data
	executionRepo    repositories.JobExecutionRepository  // Repository để track job executions
	logRepo          repositories.JobLogRepository        // Repository để ghi job logs
	cache            *redis.RedisCache                    // Cache để manage job states và prevent duplicates
	redisCache       *redis.RedisCache                    // Redis cache instance for cleanup operations
	logger           *logger.Logger                       // Logger để ghi log activities
	executor         JobExecutor                          // Executor để thực thi jobs
	runningJobs      map[string]context.CancelFunc        // Map tracking đang running jobs với cancel functions
	runningJobsMutex sync.RWMutex                         // Mutex để protect runningJobs map
	stopChan         chan struct{}                        // Channel để signal scheduler stop
}

// NewScheduler - Constructor để tạo Scheduler mới
// Khởi tạo với tất cả dependencies và empty running jobs map
func NewScheduler(
	jobRepo repositories.BackgroundJobRepository,
	executionRepo repositories.JobExecutionRepository,
	logRepo repositories.JobLogRepository,
	cache *redis.RedisCache,
	logger *logger.Logger,
	executor JobExecutor,
) *Scheduler {
	scheduler := gocron.NewScheduler(time.UTC) // Sử dụng UTC timezone
	return &Scheduler{
		scheduler:     scheduler,
		jobRepo:       jobRepo,
		executionRepo: executionRepo,
		logRepo:       logRepo,
		cache:         cache,
		redisCache:    cache, // Same instance for both fields
		logger:        logger,
		executor:      executor,
		runningJobs:   make(map[string]context.CancelFunc),
		stopChan:      make(chan struct{}),
	}
}

// Start - Khởi động scheduler và load tất cả active jobs
// Luồng xử lý:
// 1. Load tất cả jobs có status PENDING từ database
// 2. Schedule từng job theo cron expression hoặc scheduled time
// 3. Start scheduler background processing
func (s *Scheduler) Start(ctx context.Context) error {
	s.logger.Info("Starting job scheduler")

	// Load and schedule all active jobs
	if err := s.loadAndScheduleJobs(ctx); err != nil {
		return fmt.Errorf("failed to load jobs: %w", err)
	}

	// Start the scheduler
	s.scheduler.StartAsync()

	// Start background processes
	go s.refreshJobsRoutine(ctx)
	go s.cleanupRoutine(ctx)

	s.logger.Info("Job scheduler started successfully")
	return nil
}

func (s *Scheduler) Stop() {
	s.logger.Info("Stopping job scheduler")

	// Stop the scheduler
	s.scheduler.Stop()

	// Cancel all running jobs
	s.runningJobsMutex.Lock()
	for jobID, cancel := range s.runningJobs {
		s.logger.Info("Canceling running job", zap.String("job_id", jobID))
		cancel()
	}
	s.runningJobs = make(map[string]context.CancelFunc)
	s.runningJobsMutex.Unlock()

	// Signal background routines to stop
	close(s.stopChan)

	s.logger.Info("Job scheduler stopped")
}

func (s *Scheduler) loadAndScheduleJobs(ctx context.Context) error {
	jobs, err := s.jobRepo.GetActiveJobs(ctx)
	if err != nil {
		return fmt.Errorf("failed to get active jobs: %w", err)
	}
	for _, job := range jobs {
		if err := s.scheduleJob(job); err != nil {
			s.logger.Error("Failed to schedule job",
				zap.String("job_id", job.ID.String()),
				zap.String("job_name", job.Name),
				zap.String("error", err.Error()),
			)
		}
	}

	s.logger.Info("Loaded and scheduled jobs", zap.Int("count", len(jobs)))
	return nil
}

func (s *Scheduler) scheduleJob(job *entities.BackgroundJob) error {
	jobFunc := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		s.runningJobsMutex.Lock()
		s.runningJobs[job.ID.String()] = cancel
		s.runningJobsMutex.Unlock()

		defer func() {
			s.runningJobsMutex.Lock()
			delete(s.runningJobs, job.ID.String())
			s.runningJobsMutex.Unlock()
		}()

		s.executeJobWithLock(ctx, job)
	}

	_, err := s.scheduler.Cron(job.Schedule).Do(jobFunc)
	if err != nil {
		return fmt.Errorf("failed to schedule job with cron '%s': %w", job.Schedule, err)
	}

	nextExecution := ""
	if job.NextExecutionAt != nil {
		nextExecution = job.NextExecutionAt.Format(time.RFC3339)
	}
	s.logger.LogJobScheduled(job.ID.String(), job.Name, job.Schedule, nextExecution)
	return nil
}

// ScheduleJob schedules a single job with validation
func (s *Scheduler) ScheduleJob(ctx context.Context, job *entities.BackgroundJob) error {
	// Check if job is already running
	if s.IsJobRunning(job.ID.String()) {
		return fmt.Errorf("job %s is already running and cannot be rescheduled", job.Name)
	}

	// Remove existing schedule if any
	s.scheduler.RemoveByTag(job.ID.String())

	if !job.IsActive {
		s.logger.Info("Job is inactive, skipping scheduling",
			zap.String("job_id", job.ID.String()),
			zap.String("job_name", job.Name),
		)
		return nil
	}

	// Schedule the job
	jobFunc := func() {
		s.executeJobWithLock(ctx, job)
	}

	scheduledJob, err := s.scheduler.Cron(job.Schedule).Tag(job.ID.String()).Do(jobFunc)
	if err != nil {
		return fmt.Errorf("failed to schedule job %s: %w", job.Name, err)
	}
	// Calculate next execution time
	nextRun := scheduledJob.NextRun()
	if err := s.jobRepo.UpdateNextExecution(ctx, job.ID, nextRun); err != nil {
		s.logger.Error("Failed to update next execution time",
			zap.String("job_id", job.ID.String()),
			zap.Error(err),
		)
	}

	s.logger.Info("Job scheduled successfully",
		zap.String("job_id", job.ID.String()),
		zap.String("job_name", job.Name),
		zap.String("schedule", job.Schedule),
		zap.Time("next_run", nextRun),
	)

	return nil
}

// UnscheduleJob removes a job from the scheduler
func (s *Scheduler) UnscheduleJob(jobID uuid.UUID) error {
	jobIDStr := jobID.String()

	// Check if job is running
	if s.IsJobRunning(jobIDStr) {
		return fmt.Errorf("cannot unschedule job while it's running")
	}

	// Remove from scheduler
	s.scheduler.RemoveByTag(jobIDStr)

	s.logger.Info("Job unscheduled successfully",
		zap.String("job_id", jobIDStr),
	)

	return nil
}

// IsJobRunning checks if a job is currently running
func (s *Scheduler) IsJobRunning(jobID string) bool {
	s.runningJobsMutex.RLock()
	defer s.runningJobsMutex.RUnlock()
	_, exists := s.runningJobs[jobID]
	return exists
}

// GetRunningJobs returns list of currently running job IDs
func (s *Scheduler) GetRunningJobs() []string {
	s.runningJobsMutex.RLock()
	defer s.runningJobsMutex.RUnlock()

	jobs := make([]string, 0, len(s.runningJobs))
	for jobID := range s.runningJobs {
		jobs = append(jobs, jobID)
	}
	return jobs
}

// CanModifyJob checks if a job can be modified (not running)
func (s *Scheduler) CanModifyJob(jobID string) bool {
	return !s.IsJobRunning(jobID)
}

// Manual job execution
func (s *Scheduler) ExecuteJobNow(ctx context.Context, jobID uuid.UUID) error {
	jobIDStr := jobID.String()

	// Check if job is already running
	if s.IsJobRunning(jobIDStr) {
		return fmt.Errorf("job is already running")
	}

	// Get job details
	job, err := s.jobRepo.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("failed to get job: %w", err)
	}

	if !job.IsActive {
		return fmt.Errorf("job is not active")
	}

	// Execute job in a separate goroutine
	go s.executeJobWithLock(ctx, job)

	s.logger.Info("Manual job execution triggered",
		zap.String("job_id", jobIDStr),
		zap.String("job_name", job.Name),
	)

	return nil
}

// executeJobWithLock executes a job with proper locking mechanism
func (s *Scheduler) executeJobWithLock(ctx context.Context, job *entities.BackgroundJob) {
	jobIDStr := job.ID.String()

	// Create a cancellable context for this job execution
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Lock the job as running
	s.runningJobsMutex.Lock()
	if _, exists := s.runningJobs[jobIDStr]; exists {
		s.runningJobsMutex.Unlock()
		s.logger.Warn("Job is already running, skipping execution",
			zap.String("job_id", jobIDStr),
			zap.String("job_name", job.Name),
		)
		return
	}
	s.runningJobs[jobIDStr] = cancel
	s.runningJobsMutex.Unlock()

	// Ensure we remove the job from running list when done
	defer func() {
		s.runningJobsMutex.Lock()
		delete(s.runningJobs, jobIDStr)
		s.runningJobsMutex.Unlock()
	}()
	// Update job status to running with a fresh context
	updateCtx := context.Background()
	if err := s.jobRepo.UpdateStatus(updateCtx, job.ID, entities.JobStatusRunning); err != nil {
		s.logger.Error("Failed to update job status to running",
			zap.String("job_id", jobIDStr),
			zap.Error(err),
		)
	}

	// Execute the job
	s.executeJob(jobCtx, job)

	// Don't update status here - let executeJob handle all status updates
}

func (s *Scheduler) executeJob(ctx context.Context, job *entities.BackgroundJob) {
	jobID := job.ID.String()

	// Create a new context with longer timeout for job execution
	execCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	// Log job execution start
	s.logger.Info("Starting job execution",
		zap.String("job_id", jobID),
		zap.String("job_name", job.Name),
		zap.String("job_type", string(job.JobType)),
		zap.Time("started_at", time.Now()),
	)

	// Update job status to running with retry
	var err error
	for retry := 0; retry < 3; retry++ {
		if err = s.jobRepo.UpdateStatus(execCtx, job.ID, entities.JobStatusRunning); err == nil {
			break
		}
		s.logger.Warn("Failed to update job status, retrying",
			zap.String("job_id", jobID),
			zap.Int("retry", retry+1),
			zap.String("error", err.Error()),
		)
		time.Sleep(time.Duration(retry+1) * time.Second)
	}

	if err != nil {
		s.logger.Error("Failed to update job status to running after retries",
			zap.String("job_id", jobID),
			zap.String("error", err.Error()),
		)
		return
	}

	// Create execution record
	execution := &entities.JobExecution{
		JobID:      job.ID,
		Status:     entities.JobStatusRunning,
		StartedAt:  &[]time.Time{time.Now()}[0],
		ExecutedBy: "background-job-service",
	}

	if err := s.executionRepo.Create(execCtx, execution); err != nil {
		s.logger.Error("Failed to create execution record",
			zap.String("job_id", jobID),
			zap.String("error", err.Error()),
		)
		s.jobRepo.UpdateStatus(execCtx, job.ID, entities.JobStatusPending)
		return
	}

	s.logger.LogJobStart(jobID, job.Name)
	// Create log entry for job start
	s.createJobLog(execCtx, execution.ID, "INFO", fmt.Sprintf("Job '%s' execution started", job.Name), nil)

	// Execute the job
	startTime := time.Now()
	result, err := s.executor.ExecuteJob(execCtx, job)
	duration := time.Since(startTime).Milliseconds()

	// Determine final status
	var finalStatus entities.JobStatus
	var errorMessage string
	if err != nil {
		finalStatus = entities.JobStatusFailed
		errorMessage = err.Error()
		s.logger.LogJobError(jobID, job.Name, errorMessage)
		s.createJobLog(execCtx, execution.ID, "ERROR", fmt.Sprintf("Job execution failed: %s", errorMessage), entities.JobData{"error": errorMessage})
	} else {
		finalStatus = entities.JobStatusCompleted
		s.logger.LogJobComplete(jobID, job.Name, duration)
		var resultData entities.JobData
		if result != nil {
			resultData = *result
		}
		s.createJobLog(execCtx, execution.ID, "INFO", fmt.Sprintf("Job '%s' execution completed successfully", job.Name), resultData)
	}

	// Update execution record
	now := time.Now()
	execution.Status = finalStatus
	execution.CompletedAt = &now
	execution.Duration = &duration
	execution.ErrorMessage = errorMessage
	if result != nil {
		execution.Result = *result
	}
	if err := s.executionRepo.Update(execCtx, execution); err != nil {
		s.logger.Error("Failed to update execution record",
			zap.String("job_id", jobID),
			zap.String("error", err.Error()),
		)
	}

	// Update job status back to pending and last execution time
	if err := s.jobRepo.UpdateStatus(execCtx, job.ID, entities.JobStatusPending); err != nil {
		s.logger.Error("Failed to update job status back to pending",
			zap.String("job_id", jobID),
			zap.String("error", err.Error()),
		)
	}

	if err := s.jobRepo.UpdateLastExecution(execCtx, job.ID, now); err != nil {
		s.logger.Error("Failed to update last execution time",
			zap.String("job_id", jobID),
			zap.String("error", err.Error()),
		)
	}
}

func (s *Scheduler) createJobLog(ctx context.Context, executionID uuid.UUID, level, message string, metadata entities.JobData) {
	log := &entities.JobLog{
		ExecutionID: executionID,
		Level:       level,
		Message:     message,
		Metadata:    metadata,
		Timestamp:   time.Now(),
	}

	if err := s.logRepo.Create(ctx, log); err != nil {
		s.logger.Error("Failed to create job log",
			zap.String("execution_id", executionID.String()),
			zap.String("error", err.Error()),
		)
	}
}

// Background routine to refresh jobs every 5 minutes
func (s *Scheduler) refreshJobsRoutine(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.logger.Debug("Refreshing job schedules")
			// This would require more complex logic to detect changes
			// For now, we'll just log that we're checking
		case <-s.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}

// Background routine to cleanup old logs and executions
func (s *Scheduler) cleanupRoutine(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour) // Run daily
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.logger.Info("Running cleanup routine")
			// Delete logs older than 30 days
			cutoffTime := time.Now().AddDate(0, 0, -30)
			if err := s.logRepo.DeleteOldLogs(ctx, cutoffTime); err != nil {
				s.logger.Error("Failed to cleanup old logs", zap.String("error", err.Error()))
			}

		case <-s.stopChan:
			return
		case <-ctx.Done():
			return
		}
	}
}
