package dto

import (
	"time"

	"background-job-service/internal/domain/entities"

	"github.com/google/uuid"
)

// Auth DTOs
type LoginRequest struct {
	Username string `json:"username" validate:"required,min=3,max=50"`
	Password string `json:"password" validate:"required,min=6"`
}

type LoginResponse struct {
	Token     string       `json:"token"`
	ExpiresAt time.Time    `json:"expires_at"`
	User      UserResponse `json:"user"`
}

type RegisterRequest struct {
	Username string    `json:"username" validate:"required,min=3,max=50"`
	Email    string    `json:"email" validate:"required,email"`
	Password string    `json:"password" validate:"required,min=6"`
	FullName string    `json:"full_name" validate:"required,min=2,max=100"`
	RoleID   uuid.UUID `json:"role_id" validate:"required"`
}

// User DTOs
type CreateUserRequest struct {
	Username string    `json:"username" validate:"required,min=3,max=50"`
	Email    string    `json:"email" validate:"required,email"`
	Password string    `json:"password" validate:"required,min=6"`
	FullName string    `json:"full_name" validate:"required,min=2,max=100"`
	RoleID   uuid.UUID `json:"role_id" validate:"required"`
	IsActive *bool     `json:"is_active,omitempty"`
}

type UpdateUserRequest struct {
	Username string    `json:"username,omitempty" validate:"omitempty,min=3,max=50"`
	Email    string    `json:"email,omitempty" validate:"omitempty,email"`
	Password string    `json:"password,omitempty" validate:"omitempty,min=6"`
	FullName string    `json:"full_name,omitempty" validate:"omitempty,min=2,max=100"`
	RoleID   uuid.UUID `json:"role_id,omitempty"`
	IsActive *bool     `json:"is_active,omitempty"`
}

type UserResponse struct {
	ID        uuid.UUID     `json:"id"`
	Username  string        `json:"username"`
	Email     string        `json:"email"`
	FullName  string        `json:"full_name"`
	IsActive  bool          `json:"is_active"`
	Role      *RoleResponse `json:"role,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// Role DTOs
type CreateRoleRequest struct {
	Name        string `json:"name" validate:"required,min=2,max=50"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active,omitempty"`
}

type UpdateRoleRequest struct {
	Name        string `json:"name,omitempty" validate:"omitempty,min=2,max=50"`
	Description string `json:"description,omitempty"`
	IsActive    *bool  `json:"is_active,omitempty"`
}

type RoleResponse struct {
	ID          uuid.UUID            `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	IsActive    bool                 `json:"is_active"`
	Permissions []PermissionResponse `json:"permissions,omitempty"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

type AssignPermissionRequest struct {
	PermissionID uuid.UUID `json:"permission_id" validate:"required"`
}

// Permission DTOs
type CreatePermissionRequest struct {
	Name        string `json:"name" validate:"required,min=2,max=100"`
	Resource    string `json:"resource" validate:"required"`
	Action      string `json:"action" validate:"required"`
	Description string `json:"description"`
}

type UpdatePermissionRequest struct {
	Name        string `json:"name,omitempty" validate:"omitempty,min=2,max=100"`
	Resource    string `json:"resource,omitempty"`
	Action      string `json:"action,omitempty"`
	Description string `json:"description,omitempty"`
}

type PermissionResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Job DTOs
type CreateJobRequest struct {
	Name        string           `json:"name" validate:"required,min=3,max=100"`
	Description string           `json:"description"`
	Schedule    string           `json:"schedule" validate:"required"`
	JobType     entities.JobType `json:"job_type" validate:"required"`
	Endpoint    string           `json:"endpoint" validate:"required"`
	Method      string           `json:"method,omitempty"`
	Headers     entities.JobData `json:"headers,omitempty"`
	InputData   entities.JobData `json:"input_data,omitempty"`
	IsActive    *bool            `json:"is_active,omitempty"`
}

type UpdateJobRequest struct {
	Name        string           `json:"name,omitempty" validate:"omitempty,min=3,max=100"`
	Description string           `json:"description,omitempty"`
	Schedule    string           `json:"schedule,omitempty"`
	JobType     entities.JobType `json:"job_type,omitempty"`
	Endpoint    string           `json:"endpoint,omitempty"`
	Method      string           `json:"method,omitempty"`
	Headers     entities.JobData `json:"headers,omitempty"`
	InputData   entities.JobData `json:"input_data,omitempty"`
	IsActive    *bool            `json:"is_active,omitempty"`
}

type JobResponse struct {
	ID              uuid.UUID          `json:"id"`
	Name            string             `json:"name"`
	Description     string             `json:"description"`
	Schedule        string             `json:"schedule"`
	JobType         entities.JobType   `json:"job_type"`
	Endpoint        string             `json:"endpoint"`
	Method          string             `json:"method,omitempty"`
	Headers         entities.JobData   `json:"headers,omitempty"`
	InputData       entities.JobData   `json:"input_data,omitempty"`
	Status          entities.JobStatus `json:"status"`
	IsActive        bool               `json:"is_active"`
	LastExecutedAt  *time.Time         `json:"last_executed_at"`
	NextExecutionAt *time.Time         `json:"next_execution_at"`
	CreatedBy       uuid.UUID          `json:"created_by"`
	CreatedByUser   *UserResponse      `json:"created_by_user,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

type JobExecutionResponse struct {
	ID           uuid.UUID          `json:"id"`
	JobID        uuid.UUID          `json:"job_id"`
	Status       entities.JobStatus `json:"status"`
	StartedAt    *time.Time         `json:"started_at"`
	CompletedAt  *time.Time         `json:"completed_at"`
	Duration     *int64             `json:"duration"`
	Result       entities.JobData   `json:"result,omitempty"`
	ErrorMessage string             `json:"error_message,omitempty"`
	RetryCount   int                `json:"retry_count"`
	MaxRetries   int                `json:"max_retries"`
	ExecutedBy   string             `json:"executed_by"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// Query DTOs
type JobFilterRequest struct {
	Status    *entities.JobStatus `json:"status"`
	JobType   *entities.JobType   `json:"job_type"`
	CreatedBy *uuid.UUID          `json:"created_by"`
	IsActive  *bool               `json:"is_active"`
	Search    string              `json:"search"`
	Page      int                 `json:"page"`
	PageSize  int                 `json:"page_size"`
}

// Response wrappers
type ApiResponse[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    T      `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
}

type PaginatedResponse[T any] struct {
	Data        []T   `json:"data"`
	Total       int64 `json:"total"`
	Page        int   `json:"page"`
	PageSize    int   `json:"page_size"`
	TotalPages  int   `json:"total_pages"`
	HasNext     bool  `json:"has_next"`
	HasPrevious bool  `json:"has_previous"`
}

// Audit DTOs
type AuditLogResponse struct {
	ID           uuid.UUID                  `json:"id"`
	UserID       *uuid.UUID                 `json:"user_id"`
	Username     string                     `json:"username"`
	Action       entities.AuditAction       `json:"action"`
	ResourceType entities.AuditResourceType `json:"resource_type"`
	ResourceID   *uuid.UUID                 `json:"resource_id"`
	OldValues    entities.JobData           `json:"old_values"`
	NewValues    entities.JobData           `json:"new_values"`
	IPAddress    string                     `json:"ip_address"`
	UserAgent    string                     `json:"user_agent"`
	Success      bool                       `json:"success"`
	ErrorMessage string                     `json:"error_message"`
	Metadata     entities.JobData           `json:"metadata"`
	CreatedAt    time.Time                  `json:"created_at"`
}

type AuditFiltersRequest struct {
	UserID       *uuid.UUID                  `json:"user_id"`
	Action       *entities.AuditAction       `json:"action"`
	ResourceType *entities.AuditResourceType `json:"resource_type"`
	ResourceID   *uuid.UUID                  `json:"resource_id"`
	StartTime    *time.Time                  `json:"start_time"`
	EndTime      *time.Time                  `json:"end_time"`
	Page         int                         `json:"page"`
	PageSize     int                         `json:"page_size"`
}

type AuditStatisticsResponse struct {
	TotalRecords       int64            `json:"total_records"`
	ActionCounts       map[string]int64 `json:"action_counts"`
	ResourceTypeCounts map[string]int64 `json:"resource_type_counts"`
	TopUsers           map[string]int64 `json:"top_users"`
}

// Job Statistics DTO
type JobStatistics struct {
	TotalJobs            int64     `json:"total_jobs"`
	ActiveJobs           int64     `json:"active_jobs"`
	InactiveJobs         int64     `json:"inactive_jobs"`
	RunningJobs          int64     `json:"running_jobs"`
	TotalExecutions      int64     `json:"total_executions"`
	SuccessfulExecutions int64     `json:"successful_executions"`
	FailedExecutions     int64     `json:"failed_executions"`
	AverageExecutionTime int64     `json:"average_execution_time"`
	PeriodStart          time.Time `json:"period_start"`
	PeriodEnd            time.Time `json:"period_end"`
}

// Cleanup DTOs
type CleanupResponse struct {
	DeletedCount int64     `json:"deleted_count"`
	CutoffTime   time.Time `json:"cutoff_time"`
	Message      string    `json:"message"`
}
