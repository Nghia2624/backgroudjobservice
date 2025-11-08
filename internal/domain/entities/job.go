// Package entities chứa các domain entities chính của hệ thống Background Job Service
package entities

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JobStatus đại diện cho trạng thái hiện tại của background job
type JobStatus string

const (
	JobStatusPending   JobStatus = "PENDING"   // Job đang chờ thực thi
	JobStatusRunning   JobStatus = "RUNNING"   // Job đang chạy
	JobStatusCompleted JobStatus = "COMPLETED" // Job hoàn thành thành công
	JobStatusFailed    JobStatus = "FAILED"    // Job thất bại
	JobStatusCancelled JobStatus = "CANCELLED" // Job bị hủy
	JobStatusDisabled  JobStatus = "DISABLED"  // Job bị vô hiệu hóa
)

// JobType đại diện cho loại job execution
type JobType string

const (
	JobTypeHTTP     JobType = "HTTP"     // HTTP request job
	JobTypeDatabase JobType = "DATABASE" // Database query job
	JobTypeScript   JobType = "SCRIPT"   // Script execution job
)

// JobData đại diện cho input data của job dưới dạng JSON
type JobData map[string]interface{}

// Scan implements the sql.Scanner interface để đọc dữ liệu từ database
func (jd *JobData) Scan(value interface{}) error {
	if value == nil {
		*jd = JobData{}
		return nil
	}

	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, jd)
	case string:
		return json.Unmarshal([]byte(v), jd)
	default:
		return fmt.Errorf("cannot scan %T into JobData", value)
	}
}

// Value implements the driver.Valuer interface để ghi dữ liệu vào database
func (jd JobData) Value() (driver.Value, error) {
	return json.Marshal(jd)
}

// BackgroundJob đại diện cho một scheduled background job
type BackgroundJob struct {
	ID              uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	Name            string         `gorm:"not null;index" json:"name" validate:"required,min=3,max=100"`
	Description     string         `json:"description"`
	Schedule        string         `gorm:"not null" json:"schedule" validate:"required"` // Cron expression để định thời gian chạy
	JobType         JobType        `gorm:"not null" json:"job_type" validate:"required"`
	Endpoint        string         `gorm:"not null" json:"endpoint" validate:"required"` // URL hoặc endpoint để gọi
	Method          string         `json:"method"`                                       // HTTP method cho HTTP jobs
	Headers         JobData        `gorm:"type:jsonb" json:"headers"`                    // Request headers cho HTTP jobs
	InputData       JobData        `gorm:"type:jsonb" json:"input_data"`                 // Input parameters/body cho job
	Status          JobStatus      `gorm:"default:'PENDING'" json:"status"`
	IsActive        bool           `gorm:"default:true" json:"is_active"`        // Job có được kích hoạt hay không
	LastExecutedAt  *time.Time     `json:"last_executed_at"`                     // Lần cuối job được chạy
	NextExecutionAt *time.Time     `json:"next_execution_at"`                    // Lần tiếp theo job sẽ chạy
	CreatedBy       uuid.UUID      `gorm:"type:uuid;not null" json:"created_by"` // User tạo job
	CreatedByUser   User           `gorm:"foreignKey:CreatedBy" json:"created_by_user,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships - danh sách các lần thực thi
	Executions []JobExecution `gorm:"foreignKey:JobID" json:"executions,omitempty"`
}

// JobExecution đại diện cho một lần thực thi của background job
type JobExecution struct {
	ID           uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	JobID        uuid.UUID      `gorm:"type:uuid;not null;index" json:"job_id"`
	Job          BackgroundJob  `gorm:"foreignKey:JobID" json:"job,omitempty"`
	Status       JobStatus      `gorm:"default:'PENDING'" json:"status"`
	StartedAt    *time.Time     `json:"started_at"`                   // Thời gian bắt đầu thực thi
	CompletedAt  *time.Time     `json:"completed_at"`                 // Thời gian hoàn thành
	Duration     *int64         `json:"duration"`                     // Thời gian thực thi (milliseconds)
	Result       JobData        `gorm:"type:jsonb" json:"result"`     // Kết quả thực thi
	ErrorMessage string         `json:"error_message"`                // Thông báo lỗi nếu có
	RetryCount   int            `gorm:"default:0" json:"retry_count"` // Số lần retry
	MaxRetries   int            `gorm:"default:3" json:"max_retries"` // Số lần retry tối đa
	ExecutedBy   string         `json:"executed_by"`                  // Hệ thống thực thi (scheduler/manual)
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}

// AuditAction đại diện cho loại hành động audit
type AuditAction string

const (
	AuditActionCreate  AuditAction = "CREATE"  // Tạo mới
	AuditActionRead    AuditAction = "READ"    // Đọc/Xem
	AuditActionUpdate  AuditAction = "UPDATE"  // Cập nhật
	AuditActionDelete  AuditAction = "DELETE"  // Xóa
	AuditActionLogin   AuditAction = "LOGIN"   // Đăng nhập
	AuditActionLogout  AuditAction = "LOGOUT"  // Đăng xuất
	AuditActionExecute AuditAction = "EXECUTE" // Thực thi job
	AuditActionCancel  AuditAction = "CANCEL"  // Hủy job
)

// AuditResourceType đại diện cho loại resource được tác động
type AuditResourceType string

const (
	AuditResourceTypeUser      AuditResourceType = "USER"      // User
	AuditResourceTypeJob       AuditResourceType = "JOB"       // Background Job
	AuditResourceTypeExecution AuditResourceType = "EXECUTION" // Job Execution
	AuditResourceTypeAuth      AuditResourceType = "AUTH"      // Authentication
	AuditResourceTypeRole      AuditResourceType = "ROLE"      // Role/Permission
)

// AuditLog đại diện cho comprehensive audit trail cho tất cả operations
type AuditLog struct {
	ID           uuid.UUID         `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	UserID       *uuid.UUID        `gorm:"type:uuid;index" json:"user_id"`            // User thực hiện hành động
	Username     string            `gorm:"index" json:"username"`                     // Username để dễ tra cứu
	Action       AuditAction       `gorm:"not null;index" json:"action"`              // Hành động được thực hiện
	ResourceType AuditResourceType `gorm:"not null;index" json:"resource_type"`       // Loại resource
	ResourceID   *uuid.UUID        `gorm:"type:uuid;index" json:"resource_id"`        // ID của resource
	OldValues    JobData           `gorm:"type:jsonb" json:"old_values"`              // Giá trị cũ (trước khi thay đổi)
	NewValues    JobData           `gorm:"type:jsonb" json:"new_values"`              // Giá trị mới (sau khi thay đổi)
	IPAddress    string            `json:"ip_address"`                                // IP address của user
	UserAgent    string            `json:"user_agent"`                                // User agent browser
	Success      bool              `gorm:"default:true;index" json:"success"`         // Hành động có thành công hay không
	ErrorMsg     string            `gorm:"column:error_message" json:"error_message"` // Thông báo lỗi nếu có
	Metadata     JobData           `gorm:"type:jsonb" json:"metadata"`                // Metadata bổ sung
	CreatedAt    time.Time         `gorm:"default:CURRENT_TIMESTAMP;index" json:"created_at"`
	DeletedAt    gorm.DeletedAt    `gorm:"index" json:"-"`
}

// JobLog đại diện cho detailed logs cho job executions
type JobLog struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	ExecutionID uuid.UUID      `gorm:"type:uuid;not null;index" json:"execution_id"` // ID của job execution
	Execution   JobExecution   `gorm:"foreignKey:ExecutionID" json:"execution,omitempty"`
	Level       string         `gorm:"not null" json:"level"`      // Log level: INFO, WARN, ERROR
	Message     string         `gorm:"not null" json:"message"`    // Nội dung log message
	Metadata    JobData        `gorm:"type:jsonb" json:"metadata"` // Metadata bổ sung
	Timestamp   time.Time      `gorm:"default:CURRENT_TIMESTAMP" json:"timestamp"`
	CreatedAt   time.Time      `json:"created_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// BeforeCreate hooks - tự động generate UUID nếu chưa có
func (j *BackgroundJob) BeforeCreate(tx *gorm.DB) error {
	if j.ID == uuid.Nil {
		j.ID = uuid.New()
	}
	return nil
}

func (je *JobExecution) BeforeCreate(tx *gorm.DB) error {
	if je.ID == uuid.Nil {
		je.ID = uuid.New()
	}
	return nil
}

func (jl *JobLog) BeforeCreate(tx *gorm.DB) error {
	if jl.ID == uuid.Nil {
		jl.ID = uuid.New()
	}
	return nil
}

// Business methods - các phương thức business logic

// CanBeModified kiểm tra job có thể được chỉnh sửa hay không
// Jobs chỉ có thể sửa đổi khi KHÔNG đang chạy
// Điều này đảm bảo tính toàn vẹn của job execution
func (j *BackgroundJob) CanBeModified() bool {
	// Không cho phép sửa đổi khi job đang chạy
	return j.Status != JobStatusRunning
}

// CanBeDeleted kiểm tra job có thể được xóa hay không
// Jobs chỉ có thể xóa khi KHÔNG đang chạy
func (j *BackgroundJob) CanBeDeleted() bool {
	// Không cho phép xóa khi job đang chạy
	return j.Status != JobStatusRunning
}

// IsExecutable kiểm tra job có thể được thực thi hay không
func (j *BackgroundJob) IsExecutable() bool {
	return j.IsActive && j.Status != JobStatusRunning && j.Status != JobStatusDisabled
}

// CalculateDuration tính toán thời gian thực thi job
func (je *JobExecution) CalculateDuration() {
	if je.StartedAt != nil && je.CompletedAt != nil {
		duration := je.CompletedAt.Sub(*je.StartedAt).Milliseconds()
		je.Duration = &duration
	}
}

// IsRunning kiểm tra job execution có đang chạy hay không
func (je *JobExecution) IsRunning() bool {
	return je.Status == JobStatusRunning
}

// IsCompleted kiểm tra job execution đã hoàn thành hay chưa
func (je *JobExecution) IsCompleted() bool {
	return je.Status == JobStatusCompleted || je.Status == JobStatusFailed || je.Status == JobStatusCancelled
}

func (al *AuditLog) BeforeCreate(tx *gorm.DB) error {
	if al.ID == uuid.Nil {
		al.ID = uuid.New()
	}
	return nil
}
