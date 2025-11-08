package controllers

import (
	"background-job-service/internal/domain/entities"
	"background-job-service/internal/domain/repositories"
	"background-job-service/internal/domain/services"
	"background-job-service/internal/domain/usecases"
	"background-job-service/internal/infrastructure/logger"
	"background-job-service/internal/infrastructure/scheduler"
	"background-job-service/internal/presentation/dto"
	"background-job-service/internal/presentation/middleware"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// JobController - Controller xử lý tất cả các hoạt động liên quan đến background jobs
// Bao gồm: CRUD operations, scheduling, monitoring, execution control
// Tích hợp với scheduler để quản lý job execution và audit logging
type JobController struct {
	jobUseCase   *usecases.JobUseCase  // Use case để xử lý business logic của jobs
	scheduler    *scheduler.Scheduler  // Scheduler để quản lý job execution
	auditService services.AuditService // Service để ghi log audit trail
	logger       *logger.Logger        // Logger để ghi log ứng dụng
	validator    *validator.Validate   // Validator để validate request data
}

// NewJobController - Constructor để tạo JobController mới
// Khởi tạo tất cả dependencies cần thiết cho job management operations
func NewJobController(
	jobUseCase *usecases.JobUseCase,
	scheduler *scheduler.Scheduler,
	auditService services.AuditService,
	logger *logger.Logger,
) *JobController {
	return &JobController{
		jobUseCase:   jobUseCase,
		scheduler:    scheduler,
		auditService: auditService,
		logger:       logger,
		validator:    validator.New(),
	}
}

// @Summary Create a new background job
// @Description Create a new background job with scheduling
// @Tags jobs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param request body dto.CreateJobRequest true "Job data"
// @Success 201 {object} dto.ApiResponse[dto.JobResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 401 {object} dto.ApiResponse[any]
// @Router /jobs [post]
// CreateJob - Tạo job mới với scheduling configuration
// Luồng xử lý:
// 1. Validate request format và required fields
// 2. Extract user ID từ JWT context
// 3. Tạo job entity với thông tin từ request
// 4. Call JobUseCase để create job (validation, cron parsing, persistence)
// 5. Log audit trail cho job creation
// 6. Return job information đã tạo
func (jc *JobController) CreateJob(c *gin.Context) {
	var req dto.CreateJobRequest

	// Bind và validate JSON request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request data",
		})
		return
	}

	// Validate các required fields theo struct tags
	if err := jc.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Lấy user ID từ context (đã được set bởi auth middleware)
	userID, _ := middleware.GetCurrentUserID(c)

	// Tạo job entity từ request data
	job := &entities.BackgroundJob{
		Name:        req.Name,
		Description: req.Description,
		Schedule:    req.Schedule,                         // Cron expression hoặc one-time schedule
		JobType:     req.JobType,                          // HTTP, DATABASE, SCRIPT
		Endpoint:    req.Endpoint,                         // URL cho HTTP jobs
		Method:      req.Method,                           // HTTP method cho HTTP jobs
		Headers:     req.Headers,                          // Custom headers cho HTTP requests
		InputData:   req.InputData,                        // Request body hoặc input parameters
		IsActive:    req.IsActive == nil || *req.IsActive, // Mặc định active nếu không specify
		CreatedBy:   userID,                               // Track user tạo job
	}

	// Create job thông qua JobUseCase (validation, scheduling setup, etc.)
	if err := jc.jobUseCase.CreateJob(c.Request.Context(), job); err != nil {
		jc.logger.Error("Failed to create job", zap.Error(err))
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Ghi audit log cho job creation với detailed metadata
	jc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionCreate,
		entities.AuditResourceTypeJob,
		&job.ID,
		map[string]interface{}{
			"job_name":  job.Name,
			"job_type":  job.JobType,
			"schedule":  job.Schedule,
			"endpoint":  job.Endpoint,
			"is_active": job.IsActive,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	// Get created job with relationships
	createdJob, err := jc.jobUseCase.GetJob(c.Request.Context(), job.ID)
	if err != nil {
		jc.logger.Error("Failed to get created job", zap.Error(err))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve created job",
		})
		return
	}

	response := jc.mapJobToResponse(createdJob)

	c.JSON(http.StatusCreated, dto.ApiResponse[dto.JobResponse]{
		Success: true,
		Message: "Job created successfully",
		Data:    response,
	})
}

// @Summary Get a background job by ID
// @Description Get details of a specific background job
// @Tags jobs
// @Produce json
// @Security BearerAuth
// @Param id path string true "Job ID"
// @Success 200 {object} dto.ApiResponse[dto.JobResponse]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /jobs/{id} [get]
// GetJob - Lấy thông tin chi tiết của job theo ID
// Luồng xử lý:
// 1. Parse và validate job ID từ URL parameter
// 2. Call JobUseCase để retrieve job với full information
// 3. Map job entity sang response DTO
// 4. Return job details với execution history
func (jc *JobController) GetJob(c *gin.Context) {
	// Parse job ID từ URL parameter
	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid job ID",
		})
		return
	}

	// Lấy job từ database với eager loading relationships
	job, err := jc.jobUseCase.GetJob(c.Request.Context(), jobID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job not found",
		})
		return
	}

	// Map job entity sang response DTO với full details
	response := jc.mapJobToResponse(job)

	c.JSON(http.StatusOK, dto.ApiResponse[dto.JobResponse]{
		Success: true,
		Data:    response,
	})
}

// @Summary Update a background job
// @Description Update an existing background job
// @Tags jobs
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Job ID"
// @Param request body dto.UpdateJobRequest true "Updated job data"
// @Success 200 {object} dto.ApiResponse[dto.JobResponse]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /jobs/{id} [put]
// UpdateJob - Cập nhật thông tin job existing
// Luồng xử lý:
// 1. Parse và validate job ID từ URL parameter
// 2. Bind và validate request data từ JSON body
// 3. Call JobUseCase để update job với business logic validation
// 4. Log audit trail cho job modification
// 5. Return updated job information
func (jc *JobController) UpdateJob(c *gin.Context) {
	// Parse job ID từ URL parameter
	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid job ID",
		})
		return
	}

	// Bind request data từ JSON body
	var req dto.UpdateJobRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid request data",
		})
		return
	}

	// Validate request data theo struct validation tags
	if err := jc.validator.Struct(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Lấy user ID cho audit logging
	userID, _ := middleware.GetCurrentUserID(c)

	// Update job thông qua UseCase - handles business logic và validation
	updatedJob, oldValues, err := jc.jobUseCase.UpdateJobFromRequest(c.Request.Context(), jobID, req, userID.String())
	if err != nil {
		jc.handleUseCaseError(c, err)
		return
	}

	// Tạo new values map cho audit logging
	newValues := map[string]interface{}{
		"name":        updatedJob.Name,
		"description": updatedJob.Description,
		"schedule":    updatedJob.Schedule,
		"endpoint":    updatedJob.Endpoint,
		"is_active":   updatedJob.IsActive,
	}

	jc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionUpdate,
		entities.AuditResourceTypeJob,
		&updatedJob.ID,
		map[string]interface{}{
			"old_values": oldValues,
			"new_values": newValues,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	response := jc.mapJobToResponse(updatedJob)

	c.JSON(http.StatusOK, dto.ApiResponse[dto.JobResponse]{
		Success: true,
		Message: "Job updated successfully",
		Data:    response,
	})
}

// @Summary Delete a background job
// @Description Delete an existing background job
// @Tags jobs
// @Produce json
// @Security BearerAuth
// @Param id path string true "Job ID"
// @Success 200 {object} dto.ApiResponse[any]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /jobs/{id} [delete]
// DeleteJob - Xóa job existing khỏi hệ thống
// Luồng xử lý:
// 1. Parse và validate job ID từ URL parameter
// 2. Kiểm tra job existence và trạng thái có thể xóa được không
// 3. Call JobUseCase để delete job (handles stopping scheduler, cleanup)
// 4. Log audit trail cho job deletion
// 5. Return success response
func (jc *JobController) DeleteJob(c *gin.Context) {
	// Parse job ID từ URL parameter với validation
	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid job ID",
		})
		return
	}
	// Lấy job information trước khi delete để audit logging
	job, err := jc.jobUseCase.GetJob(c.Request.Context(), jobID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job not found",
		})
		return
	}

	// Extract user ID cho audit logging và ownership validation
	userID, _ := middleware.GetCurrentUserID(c)

	// Delete job thông qua UseCase - handles scheduler removal, database cleanup
	if err := jc.jobUseCase.DeleteJob(c.Request.Context(), jobID, userID.String()); err != nil {
		jc.handleUseCaseError(c, err)
		return
	}

	// Ghi audit log cho job deletion với job metadata
	jc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionDelete,
		entities.AuditResourceTypeJob,
		&job.ID,
		map[string]interface{}{
			"job_name": job.Name,
			"job_type": job.JobType,
			"schedule": job.Schedule,
			"endpoint": job.Endpoint,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	c.JSON(http.StatusOK, dto.ApiResponse[any]{
		Success: true,
		Message: "Job deleted successfully",
	})
}

// @Summary List background jobs
// @Description Get a paginated list of background jobs with filters
// @Tags jobs
// @Produce json
// @Security BearerAuth
// @Param status query string false "Job status filter"
// @Param job_type query string false "Job type filter"
// @Param created_by query string false "Created by user ID filter"
// @Param is_active query bool false "Active status filter"
// @Param search query string false "Search term"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(10)
// @Success 200 {object} dto.ApiResponse[dto.PaginatedResponse[dto.JobResponse]]
// @Router /jobs [get]
// ListJobs - Lấy danh sách jobs với pagination và filtering
// Luồng xử lý:
// 1. Parse và validate query parameters (pagination, filters)
// 2. Build JobFilter object từ request parameters
// 3. Apply ownership filtering nếu user không có admin permission
// 4. Call JobUseCase để retrieve jobs với filters
// 5. Map jobs sang response DTOs với pagination metadata
// 6. Return paginated job list
func (jc *JobController) ListJobs(c *gin.Context) {
	// Parse pagination parameters với default values
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	search := c.Query("search")

	// Validate và set default values cho pagination
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 { // Limit maximum page size để tránh performance issues
		pageSize = 10
	}

	offset := (page - 1) * pageSize

	// Xây dựng filter object từ query parameters
	filter := repositories.JobFilter{
		Search: search, // Search trong job name, description
		Limit:  pageSize,
		Offset: offset,
	}

	// Parse optional status filter (idle, running, completed, failed)
	if status := c.Query("status"); status != "" {
		jobStatus := entities.JobStatus(status)
		filter.Status = &jobStatus
	}

	// Parse optional job type filter (HTTP, DATABASE, SCRIPT)
	if jobType := c.Query("job_type"); jobType != "" {
		jType := entities.JobType(jobType)
		filter.JobType = &jType
	}

	// Parse optional created_by user filter
	if createdBy := c.Query("created_by"); createdBy != "" {
		if userID, err := uuid.Parse(createdBy); err == nil {
			filter.CreatedBy = &userID
		}
	}

	// Apply ownership filtering nếu được set bởi ownership middleware
	// Middleware sẽ set filter này nếu user không có admin permission
	if filterUserID, exists := c.Get("filter_user_id"); exists {
		if userIDStr, ok := filterUserID.(string); ok {
			if userID, err := uuid.Parse(userIDStr); err == nil {
				filter.CreatedBy = &userID // Chỉ show jobs của user này
				jc.logger.Info("Applied user ownership filter",
					zap.String("user_id", userID.String()),
				)
			}
		}
	}

	// Parse optional active status filter
	if isActiveStr := c.Query("is_active"); isActiveStr != "" {
		if isActive, err := strconv.ParseBool(isActiveStr); err == nil {
			filter.IsActive = &isActive
		}
	}

	// Retrieve jobs với filters từ database
	jobs, total, err := jc.jobUseCase.ListJobs(c.Request.Context(), filter)
	if err != nil {
		jc.logger.Error("Failed to list jobs", zap.Error(err))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve jobs",
		})
		return
	}

	// Map job entities sang response DTOs với full information
	jobResponses := make([]dto.JobResponse, len(jobs))
	for i, job := range jobs {
		jobResponses[i] = jc.mapJobToResponse(job)
	}

	// Calculate pagination metadata
	totalPages := (total + int64(pageSize) - 1) / int64(pageSize)

	// Build paginated response với navigation information
	response := dto.PaginatedResponse[dto.JobResponse]{
		Data:        jobResponses,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		TotalPages:  int(totalPages),
		HasNext:     page < int(totalPages),
		HasPrevious: page > 1,
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.PaginatedResponse[dto.JobResponse]]{
		Success: true,
		Data:    response,
	})
}

// @Summary Execute job manually
// @Description Trigger manual execution of a background job
// @Tags jobs
// @Produce json
// @Security BearerAuth
// @Param id path string true "Job ID"
// @Success 200 {object} dto.ApiResponse[any]
// @Failure 400 {object} dto.ApiResponse[any]
// @Failure 404 {object} dto.ApiResponse[any]
// @Router /jobs/{id}/execute [post]
// ExecuteJob - Thực thi job manually (ngoài schedule tự động)
// Luồng xử lý:
// 1. Parse và validate job ID từ URL parameter
// 2. Kiểm tra job existence và trạng thái có thể execute không
// 3. Call JobUseCase để trigger manual execution
// 4. Log audit trail cho manual execution
// 5. Return execution confirmation
func (jc *JobController) ExecuteJob(c *gin.Context) {
	// Parse job ID từ URL parameter với validation
	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid job ID",
		})
		return
	}

	// Kiểm tra job existence trước khi execute
	job, err := jc.jobUseCase.GetJob(c.Request.Context(), jobID)
	if err != nil {
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job not found",
		})
		return
	}

	// Kiểm tra job không đang running để tránh duplicate execution
	if job.Status == entities.JobStatusRunning {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job is already running",
		})
		return
	}

	// Extract user ID cho audit logging và permission check
	userID, _ := middleware.GetCurrentUserID(c)

	// Execute job manually qua UseCase - handles validation, scheduling, execution
	if err := jc.jobUseCase.ExecuteJobManually(c.Request.Context(), jobID, userID.String()); err != nil {
		jc.logger.Error("Failed to execute job manually", zap.Error(err))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Ghi audit log cho manual job execution
	jc.auditService.LogAction(
		c.Request.Context(),
		&userID,
		entities.AuditActionExecute,
		entities.AuditResourceTypeJob,
		&job.ID,
		map[string]interface{}{
			"job_name":       job.Name,
			"job_type":       job.JobType,
			"execution_type": "manual",
			"endpoint":       job.Endpoint,
		},
		c.ClientIP(),
		c.GetHeader("User-Agent"),
	)

	c.JSON(http.StatusOK, dto.ApiResponse[any]{
		Success: true,
		Message: "Job execution started",
	})
}

// @Summary Get job executions
// @Description Get execution history for a specific job
// @Tags jobs
// @Produce json
// @Security BearerAuth
// @Param id path string true "Job ID"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size" default(10)
// @Success 200 {object} dto.ApiResponse[dto.PaginatedResponse[dto.JobExecutionResponse]]
// GetJobExecutions - Lấy lịch sử execution của job cụ thể
// Luồng xử lý:
// 1. Parse và validate job ID từ URL parameter
// 2. Parse pagination parameters từ query string
// 3. Call JobUseCase để retrieve execution history
// 4. Map execution entities sang response DTOs
// 5. Return paginated execution history
func (jc *JobController) GetJobExecutions(c *gin.Context) {
	// Parse job ID từ URL parameter với validation
	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid job ID",
		})
		return
	}

	// Parse pagination parameters với default values
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	// Validate và set default values cho pagination
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 { // Limit để tránh performance issues
		pageSize = 10
	}

	offset := (page - 1) * pageSize

	// Retrieve execution history từ database với pagination
	executions, total, err := jc.jobUseCase.GetExecutionsByJob(c.Request.Context(), jobID, pageSize, offset)
	if err != nil {
		jc.logger.Error("Failed to get job executions", zap.Error(err))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve job executions",
		})
		return
	}

	// Map execution entities sang response DTOs với full details
	executionResponses := make([]dto.JobExecutionResponse, len(executions))
	for i, execution := range executions {
		executionResponses[i] = dto.JobExecutionResponse{
			ID:           execution.ID,
			JobID:        execution.JobID,
			Status:       execution.Status,       // PENDING, RUNNING, COMPLETED, FAILED
			StartedAt:    execution.StartedAt,    // Thời điểm bắt đầu execution
			CompletedAt:  execution.CompletedAt,  // Thời điểm hoàn thành execution
			Duration:     execution.Duration,     // Thời gian thực thi (milliseconds)
			Result:       execution.Result,       // Response data từ job execution
			ErrorMessage: execution.ErrorMessage, // Error details nếu failed
			RetryCount:   execution.RetryCount,   // Số lần đã retry
			MaxRetries:   execution.MaxRetries,   // Số lần retry tối đa
			ExecutedBy:   execution.ExecutedBy,   // User trigger execution
			CreatedAt:    execution.CreatedAt,
			UpdatedAt:    execution.UpdatedAt,
		}
	}

	// Calculate pagination metadata
	totalPages := (total + int64(pageSize) - 1) / int64(pageSize)

	// Build paginated response với navigation information
	response := dto.PaginatedResponse[dto.JobExecutionResponse]{
		Data:        executionResponses,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		TotalPages:  int(totalPages),
		HasNext:     page < int(totalPages),
		HasPrevious: page > 1,
	}

	c.JSON(http.StatusOK, dto.ApiResponse[dto.PaginatedResponse[dto.JobExecutionResponse]]{
		Success: true,
		Data:    response,
	})
}

// mapJobToResponse - Helper method để map job entity sang response DTO
// Converts domain entity sang presentation DTO với full information
// Bao gồm: job details, creator user info, execution metadata
func (jc *JobController) mapJobToResponse(job *entities.BackgroundJob) dto.JobResponse {
	response := dto.JobResponse{
		ID:              job.ID,
		Name:            job.Name,
		Description:     job.Description,
		Schedule:        job.Schedule,        // Cron expression hoặc one-time schedule
		JobType:         job.JobType,         // HTTP, DATABASE, SCRIPT
		Endpoint:        job.Endpoint,        // Target URL cho HTTP jobs
		Method:          job.Method,          // HTTP method (GET, POST, etc.)
		Headers:         job.Headers,         // Custom headers cho HTTP requests
		InputData:       job.InputData,       // Request body hoặc input parameters
		Status:          job.Status,          // Current execution status
		IsActive:        job.IsActive,        // Có được schedule execution không
		LastExecutedAt:  job.LastExecutedAt,  // Lần cuối cùng được execute
		NextExecutionAt: job.NextExecutionAt, // Lần tiếp theo sẽ được execute
		CreatedBy:       job.CreatedBy,       // User ID tạo job
		CreatedAt:       job.CreatedAt,
		UpdatedAt:       job.UpdatedAt,
	}

	// Map creator user information nếu available (eager loading)
	if job.CreatedByUser.ID != uuid.Nil {
		response.CreatedByUser = &dto.UserResponse{
			ID:       job.CreatedByUser.ID,
			Username: job.CreatedByUser.Username,
			Email:    job.CreatedByUser.Email,
			FullName: job.CreatedByUser.FullName,
		}
	}
	return response
}

// handleUseCaseError - Xử lý errors từ use case layer và return appropriate HTTP responses
// Converts domain errors thành HTTP status codes và user-friendly messages
func (jc *JobController) handleUseCaseError(c *gin.Context, err error) {
	jc.logger.Error("UseCase error", zap.Error(err))

	// Handle domain-specific errors với appropriate HTTP status codes
	switch {
	case errors.Is(err, usecases.ErrJobNotFound):
		c.JSON(http.StatusNotFound, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job not found",
		})
	case errors.Is(err, usecases.ErrJobCannotBeModified):
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job cannot be modified in its current state",
		})
	case errors.Is(err, usecases.ErrJobCannotBeDeleted):
		c.JSON(http.StatusConflict, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job cannot be deleted while it is running",
			Message: "Please wait for the job to complete or stop it first",
		})
	case errors.Is(err, usecases.ErrInvalidCronExpression):
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Invalid cron expression",
		})
	case errors.Is(err, usecases.ErrDuplicateJob):
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "A job with the same name, schedule, and endpoint already exists",
		})
	case errors.Is(err, usecases.ErrJobAlreadyRunning):
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job is already running",
		})
	case errors.Is(err, usecases.ErrJobNotExecutable):
		c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
			Success: false,
			Error:   "Job is not in an executable state",
		})
	default:
		// Generic error handling
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "An internal error occurred",
		})
	}
}

// @Summary Get job statistics
// @Description Get comprehensive job execution statistics
// @Tags monitoring
// @Produce json
// @Security BearerAuth
// @Param start_time query string false "Start time (RFC3339)"
// @Param end_time query string false "End time (RFC3339)"
// @Success 200 {object} dto.ApiResponse[usecases.JobStatistics]
// @Router /monitoring/stats [get]
// GetJobStatistics - Lấy thống kê toàn diện về job execution
// Luồng xử lý:
// 1. Parse optional time range parameters từ query string
// 2. Call JobUseCase để calculate statistics
// 3. Return comprehensive statistics data
func (jc *JobController) GetJobStatistics(c *gin.Context) {
	// Parse optional time parameters để filter statistics theo time range
	var startTime, endTime *time.Time

	// Parse start_time parameter nếu được provide
	if startTimeStr := c.Query("start_time"); startTimeStr != "" {
		parsedStartTime, err := time.Parse(time.RFC3339, startTimeStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
				Success: false,
				Error:   "Invalid start_time format, use RFC3339",
			})
			return
		}
		startTime = &parsedStartTime
	}

	// Parse end_time parameter nếu được provide
	if endTimeStr := c.Query("end_time"); endTimeStr != "" {
		parsedEndTime, err := time.Parse(time.RFC3339, endTimeStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, dto.ApiResponse[any]{
				Success: false,
				Error:   "Invalid end_time format, use RFC3339",
			})
			return
		}
		endTime = &parsedEndTime
	}

	// Calculate job statistics từ database với optional time filtering
	stats, err := jc.jobUseCase.GetJobStatistics(c.Request.Context(), startTime, endTime)
	if err != nil {
		jc.logger.Error("Failed to get job statistics", zap.Error(err))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve job statistics",
		})
		return
	}

	// Map statistics sang response DTO với comprehensive metrics
	c.JSON(http.StatusOK, dto.ApiResponse[dto.JobStatistics]{
		Success: true,
		Data: dto.JobStatistics{
			TotalJobs:            stats.TotalJobs,            // Tổng số jobs trong system
			ActiveJobs:           stats.ActiveJobs,           // Jobs đang active (được schedule)
			InactiveJobs:         stats.InactiveJobs,         // Jobs bị disable
			RunningJobs:          stats.RunningJobs,          // Jobs đang execute
			TotalExecutions:      stats.TotalExecutions,      // Tổng số lần execution
			SuccessfulExecutions: stats.SuccessfulExecutions, // Số lần execution thành công
			FailedExecutions:     stats.FailedExecutions,     // Số lần execution thất bại
			AverageExecutionTime: stats.AverageExecutionTime, // Thời gian execution trung bình
			PeriodStart:          stats.PeriodStart,          // Thời điểm bắt đầu period
			PeriodEnd:            stats.PeriodEnd,            // Thời điểm kết thúc period
		},
	})
}

// @Summary Get running jobs
// @Description Get list of currently running jobs
// @Tags monitoring
// @Produce json
// @Security BearerAuth
// @Success 200 {object} dto.ApiResponse[[]string]
// @Router /monitoring/running-jobs [get]
// GetRunningJobs - Lấy danh sách jobs đang chạy hiện tại
// Luồng xử lý:
// 1. Call JobUseCase để get list of running jobs
// 2. Return job names/IDs của các jobs đang execute
func (jc *JobController) GetRunningJobs(c *gin.Context) {
	// Retrieve list of currently running jobs từ scheduler/database
	runningJobs, err := jc.jobUseCase.GetRunningJobs(c.Request.Context())
	if err != nil {
		jc.logger.Error("Failed to get running jobs", zap.Error(err))
		c.JSON(http.StatusInternalServerError, dto.ApiResponse[any]{
			Success: false,
			Error:   "Failed to retrieve running jobs",
		})
		return
	}

	// Return running jobs list với count information
	c.JSON(http.StatusOK, dto.ApiResponse[[]string]{
		Success: true,
		Data:    runningJobs,
		Message: fmt.Sprintf("Found %d running jobs", len(runningJobs)),
	})
}
